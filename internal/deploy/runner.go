package deploy

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"depman/internal/appconn"
	"depman/internal/cache"
	"depman/internal/connector/git"
	connssh "depman/internal/connector/ssh"
	"depman/internal/model"
	"depman/internal/store"
)

type Runner struct {
	Store *store.Store
	Cache *cache.DiskStore
}

func (r *Runner) Start(jobID string) {
	go r.run(jobID)
}

func (r *Runner) run(jobID string) {
	job, err := r.Store.GetDeployJob(jobID)
	if err != nil {
		log.Printf("deploy: get job %s: %v", jobID, err)
		return
	}
	pe, err := r.Store.GetProjectEnv(job.ProjectEnvID)
	if err != nil {
		_ = r.fail(jobID, "", "", err.Error())
		return
	}

	syncMode := strings.ToLower(strings.TrimSpace(pe.SyncMode))
	if syncMode == "" {
		syncMode = model.SyncModeNone
	}
	sshIDs := pe.SSHCredIDs
	if len(sshIDs) == 0 && strings.TrimSpace(pe.SSHCredID) != "" {
		sshIDs = []string{pe.SSHCredID}
	}
	needSSH := strings.TrimSpace(pe.Script) != "" || syncMode == model.SyncModeUpload
	if needSSH && len(sshIDs) == 0 {
		_ = r.fail(jobID, pe.ID, "", "未配置 SSH 主机")
		return
	}
	if syncMode == model.SyncModeUpload && pe.GitCredID == "" {
		_ = r.fail(jobID, pe.ID, "", "上传同步未配置 Git 认证凭据")
		return
	}
	if syncMode == model.SyncModeUpload && strings.TrimSpace(pe.GitURL) == "" {
		_ = r.fail(jobID, pe.ID, "", "上传同步未配置仓库 URL")
		return
	}
	if syncMode == model.SyncModeNone && strings.TrimSpace(pe.Script) == "" {
		_ = r.fail(jobID, pe.ID, "", "未配置发布脚本")
		return
	}

	start := time.Now()
	_ = r.Store.UpdateDeployJob(jobID, "running", "", "", &start, nil)
	_ = r.Store.MarkProjectEnvDeploy(pe.ID, "running", start)

	var logBuf strings.Builder
	appendLog := func(s string) {
		logBuf.WriteString(s)
		if !strings.HasSuffix(s, "\n") {
			logBuf.WriteByte('\n')
		}
		_ = r.Store.UpdateDeployJob(jobID, "running", logBuf.String(), "", &start, nil)
	}

	ctx := context.Background()
	var localDir string

	if syncMode == model.SyncModeUpload {
		if r.Cache == nil {
			_ = r.fail(jobID, pe.ID, logBuf.String(), "内容缓存未配置，无法拉取 Git")
			return
		}
		gitCred, gitSecret, err := r.Store.ResolveAuth(pe.GitCredID)
		if err != nil {
			_ = r.fail(jobID, pe.ID, logBuf.String(), "读取 Git 凭据失败: "+err.Error())
			return
		}
		ref := strings.TrimSpace(pe.GitRef)
		if ref == "" {
			ref = "master"
		}
		gitURL := strings.TrimSpace(pe.GitURL)
		// Build config from auth credential but force task-level repo URL so
		// http(s) Basic auth is chosen even when the shared cred is host-only.
		authSrc := gitCred
		authSrc.Host = gitURL
		authSrc.Port = 0
		cfg := appconn.GitConfig(authSrc, gitSecret)
		if strings.TrimSpace(cfg.Endpoint.BaseURL) == "" {
			_ = r.fail(jobID, pe.ID, logBuf.String(), "仓库 URL 无效：请填写完整 http(s)://…/repo.git")
			return
		}
		localDir = filepath.Join(r.Cache.Root(), "jobs", jobID)
		if err := os.MkdirAll(filepath.Dir(localDir), 0o755); err != nil {
			_ = r.fail(jobID, pe.ID, logBuf.String(), "创建任务目录失败: "+err.Error())
			return
		}
		appendLog(fmt.Sprintf("[depman] git fetch %s ref=%s → %s", cfg.Endpoint.BaseURL, ref, localDir))
		if err := git.New(cfg).EnsureWorktree(ctx, localDir, ref); err != nil {
			_ = r.fail(jobID, pe.ID, logBuf.String(), "Git 拉取失败: "+err.Error())
			return
		}
		fileN, samples, err := git.CountWorktreeFiles(localDir)
		if err != nil {
			_ = r.fail(jobID, pe.ID, logBuf.String(), "检查工作区失败: "+err.Error())
			return
		}
		if fileN == 0 {
			_ = r.fail(jobID, pe.ID, logBuf.String(), "Git 工作区无文件（请确认分支名与仓库内容）")
			return
		}
		appendLog(fmt.Sprintf("[depman] git ok (%d files)", fileN))
		if len(samples) > 0 {
			appendLog("[depman] sample: " + strings.Join(samples, ", "))
		}
	}

	remotePath := strings.TrimSpace(pe.RemotePath)
	if syncMode == model.SyncModeUpload {
		if remotePath == "" {
			remotePath = defaultRemotePath(time.Now())
			appendLog("[depman] remotePath empty → " + remotePath)
		}
	}

	status := "ok"
	errMsg := ""
	total := len(sshIDs)
	if total == 0 {
		total = 1
	}
	for i, sshID := range sshIDs {
		cred, secret, err := r.Store.ResolveAuth(sshID)
		if err != nil {
			_ = r.fail(jobID, pe.ID, logBuf.String(), "读取 SSH 凭据失败: "+err.Error())
			return
		}
		if strings.TrimSpace(cred.Host) == "" {
			_ = r.fail(jobID, pe.ID, logBuf.String(), "SSH 凭据未填写主机（公共认证池不能直接作为发布目标）")
			return
		}
		sshCli := connssh.New(connssh.ConfigFromSecret(cred.Host, cred.Port, cred.Username, secret))
		port := cred.Port
		if port <= 0 {
			port = 22
		}
		user := strings.TrimSpace(cred.Username)
		if user == "" {
			user = "root"
		}
		appendLog(fmt.Sprintf("[depman] === host %d/%d: %s@%s:%d ===", i+1, total, user, cred.Host, port))

		if syncMode == model.SyncModeUpload {
			// SFTP 不能 sudo：先 mkdir，并把目录临时归属给当前 SSH 用户，上传后再 chown 到目标属主。
			appendLog(fmt.Sprintf("[depman] prepare remote dir %s (root/sudo mkdir；非 root 时临时 chown → %s)", remotePath, user))
			prepRes, err := sshCli.Run(ctx, "", buildRemotePrepareScript(user, remotePath), 2*time.Minute)
			logBuf.WriteString(prepRes.Output)
			if !strings.HasSuffix(prepRes.Output, "\n") && prepRes.Output != "" {
				logBuf.WriteByte('\n')
			}
			_ = r.Store.UpdateDeployJob(jobID, "running", logBuf.String(), "", &start, nil)
			if err != nil {
				_ = r.fail(jobID, pe.ID, logBuf.String(), fmt.Sprintf(
					"准备远端目录失败 (%s@%s → %s): %s（须 root 或免密 sudo，否则无法写入受保护路径如 /data）",
					user, cred.Host, remotePath, err.Error(),
				))
				return
			}

			appendLog(fmt.Sprintf("[depman] sftp upload → %s@%s:%s", user, cred.Host, remotePath))
			n, err := sshCli.UploadDir(ctx, localDir, remotePath, 15*time.Minute)
			if err != nil {
				_ = r.fail(jobID, pe.ID, logBuf.String(), formatUploadErr(user, cred.Host, remotePath, err))
				return
			}
			if n == 0 {
				_ = r.fail(jobID, pe.ID, logBuf.String(), fmt.Sprintf("上传结果为 0 个文件 (%s@%s:%s)", user, cred.Host, remotePath))
				return
			}
			appendLog(fmt.Sprintf("[depman] upload ok (%d files) → %s", n, remotePath))

			owner := normalizeRemoteOwner(pe.RemoteOwner)
			chownScript := buildRemoteChownScript(owner, remotePath)
			appendLog(fmt.Sprintf("[depman] chown %s → %s (root 直接执行；非 root 用 sudo -n)", owner, remotePath))
			res, err := sshCli.Run(ctx, "", chownScript, 2*time.Minute)
			logBuf.WriteString(res.Output)
			if !strings.HasSuffix(res.Output, "\n") && res.Output != "" {
				logBuf.WriteByte('\n')
			}
			_ = r.Store.UpdateDeployJob(jobID, "running", logBuf.String(), "", &start, nil)
			if err != nil {
				_ = r.fail(jobID, pe.ID, logBuf.String(), fmt.Sprintf(
					"修改属主失败 (%s@%s → %s): %s（须 root 或免密 sudo）",
					user, cred.Host, owner, err.Error(),
				))
				return
			}
		}

		if strings.TrimSpace(pe.Script) != "" {
			script := pe.Script
			if syncMode == model.SyncModeUpload {
				script = wrapScriptWithGitdir(remotePath, pe.Script)
			}
			appendLog(fmt.Sprintf("[depman] workDir=%q\n[depman] script:\n%s\n----------", pe.WorkDir, script))
			res, err := sshCli.Run(ctx, pe.WorkDir, script, 15*time.Minute)
			logBuf.WriteString(res.Output)
			if !strings.HasSuffix(res.Output, "\n") && res.Output != "" {
				logBuf.WriteByte('\n')
			}
			_ = r.Store.UpdateDeployJob(jobID, "running", logBuf.String(), "", &start, nil)
			if err != nil {
				status = "failed"
				errMsg = fmt.Sprintf("脚本执行失败 (%s@%s): %s", user, cred.Host, err.Error())
				break
			}
			if res.HasStderr && status == "ok" {
				status = "warn"
			}
		}
	}

	if errMsg != "" {
		appendLog("[depman] ERROR: " + errMsg)
	}
	fin := time.Now()
	_ = r.Store.UpdateDeployJob(jobID, status, logBuf.String(), errMsg, &start, &fin)
	_ = r.Store.MarkProjectEnvDeploy(pe.ID, status, fin)
	_ = r.Store.PruneDeployJobsKeepLatest(pe.ID, store.DeployHistoryKeep)
	r.pruneJobDirs(pe.ID)
}

func (r *Runner) pruneJobDirs(projectEnvID string) {
	if r.Cache == nil {
		return
	}
	keep, err := r.Store.ListDeployJobsByProjectEnv(projectEnvID, store.DeployHistoryKeep)
	if err != nil {
		return
	}
	keepIDs := make(map[string]struct{}, len(keep))
	for _, j := range keep {
		keepIDs[j.ID] = struct{}{}
	}
	root := filepath.Join(r.Cache.Root(), "jobs")
	ents, err := os.ReadDir(root)
	if err != nil {
		return
	}
	// Only remove job dirs that belong to this project-env's pruned jobs:
	// we don't know ownership from dir name alone, so remove dirs whose job id
	// is not in the keep set AND whose deploy_jobs row is gone.
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		id := e.Name()
		if _, ok := keepIDs[id]; ok {
			continue
		}
		if _, err := r.Store.GetDeployJob(id); err == nil {
			continue // still referenced (other pe or race)
		} else if err != store.ErrNotFound {
			continue
		}
		_ = os.RemoveAll(filepath.Join(root, id))
	}
}

func (r *Runner) fail(jobID, peID, logTail, msg string) error {
	fin := time.Now()
	if msg != "" {
		if logTail != "" && !strings.HasSuffix(logTail, "\n") {
			logTail += "\n"
		}
		logTail += "[depman] ERROR: " + msg + "\n"
	}
	err := r.Store.UpdateDeployJob(jobID, "failed", logTail, msg, nil, &fin)
	if peID != "" {
		_ = r.Store.MarkProjectEnvDeploy(peID, "failed", fin)
		_ = r.Store.PruneDeployJobsKeepLatest(peID, store.DeployHistoryKeep)
		r.pruneJobDirs(peID)
	}
	return err
}

// formatUploadErr keeps the failure reason visible in logs and hints common permission mistakes.
func formatUploadErr(user, host, remotePath string, err error) string {
	msg := fmt.Sprintf("上传失败 (%s@%s → %s): %s", user, host, remotePath, err.Error())
	low := strings.ToLower(err.Error())
	if strings.Contains(low, "permission denied") ||
		strings.Contains(low, "permission") ||
		strings.Contains(low, "denied") {
		msg += "；上传前已用 sudo 准备目录，若仍无权限请检查目录 ACL / SELinux 或免密 sudo 是否生效"
	}
	return msg
}

func (r *Runner) Enqueue(pe model.ProjectEnv, createdBy string) (model.DeployJob, error) {
	job, err := r.Store.CreateDeployJob(pe.ProjectID, pe.EnvID, pe.ID, pe.Script, createdBy)
	if err != nil {
		return job, err
	}
	_ = r.Store.BumpDeployCount(pe.ID)
	r.Start(job.ID)
	return job, nil
}

// defaultRemotePath is used when sync upload leaves RemotePath empty.
func defaultRemotePath(now time.Time) string {
	return "/tmp/depman-" + now.Format("200601021504")
}

// wrapScriptWithGitdir exports gitdir so publish scripts can use $gitdir.
func wrapScriptWithGitdir(remotePath, script string) string {
	return "export gitdir=" + shellSingleQuote(remotePath) + "\n" + script
}

// normalizeRemoteOwner expands empty → root:root；单段 → user:user；. 连接符改为 :（供 chown）。
func normalizeRemoteOwner(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "root:root"
	}
	if i := strings.IndexAny(raw, ":."); i >= 0 {
		user, group := raw[:i], raw[i+1:]
		// 校验已拒绝空段；此处兜底避免生成非法 chown 参数
		if user == "" || group == "" {
			return "root:root"
		}
		return user + ":" + group
	}
	return raw + ":" + raw
}

// buildRemotePrepareScript ensures remotePath exists and is writable by sshUser for SFTP.
// Prefer plain mkdir when the SSH user can write; only then fall back to sudo -n.
func buildRemotePrepareScript(sshUser, remotePath string) string {
	u := shellSingleQuote(sshUser)
	p := shellSingleQuote(remotePath)
	// root: mkdir only.
	// non-root: try mkdir as self; if dir missing/unwritable, sudo mkdir + chown to self for SFTP.
	return "if [ \"$(id -u)\" -eq 0 ]; then mkdir -p -- " + p +
		"; else " +
		"if mkdir -p -- " + p + " 2>/dev/null && [ -w " + p + " ]; then :; " +
		"else sudo -n mkdir -p -- " + p + " && sudo -n chown -R -- " + u + " " + p + "; fi; " +
		"fi"
}

// buildRemoteChownScript changes ownership after SFTP upload.
// Root runs chown directly; otherwise sudo -n (non-interactive, avoids TTY password hang).
func buildRemoteChownScript(owner, remotePath string) string {
	o := shellSingleQuote(owner)
	p := shellSingleQuote(remotePath)
	return "if [ \"$(id -u)\" -eq 0 ]; then chown -R -- " + o + " " + p +
		"; else sudo -n chown -R -- " + o + " " + p + "; fi"
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
