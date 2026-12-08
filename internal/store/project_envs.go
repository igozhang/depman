package store

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"depman/internal/model"
)

const projectEnvSelect = `SELECT id, project_id, env_id, name, ssh_cred_id, ssh_cred_ids, git_cred_id, git_url, git_ref, sync_mode, remote_path, remote_owner, script, work_dir, last_status, last_deploy_at, deploy_count, created_at, updated_at FROM project_envs`

// remoteOwnerRe: user / uid；连接符仅支持 : 或 .（如 user:group、user.group）；单段表示用户=属组
var remoteOwnerRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*(?:[:.][A-Za-z0-9_][A-Za-z0-9_-]*)?$`)

func (s *Store) ListProjectEnvs(projectID string) ([]model.ProjectEnv, error) {
	q := projectEnvSelect
	var args []any
	if projectID != "" {
		q += ` WHERE project_id=?`
		args = append(args, projectID)
	}
	q += ` ORDER BY created_at`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ProjectEnv
	for rows.Next() {
		pe, err := scanProjectEnv(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, pe)
	}
	return out, rows.Err()
}

func (s *Store) GetProjectEnv(id string) (model.ProjectEnv, error) {
	row := s.db.QueryRow(projectEnvSelect+` WHERE id=?`, id)
	pe, err := scanProjectEnv(row)
	if err == sql.ErrNoRows {
		return pe, ErrNotFound
	}
	return pe, err
}

func scanProjectEnv(row scanner) (model.ProjectEnv, error) {
	var pe model.ProjectEnv
	var lastDeploy sql.NullInt64
	var cAt, uAt int64
	var sshIDsRaw string
	err := row.Scan(
		&pe.ID, &pe.ProjectID, &pe.EnvID, &pe.Name,
		&pe.SSHCredID, &sshIDsRaw, &pe.GitCredID, &pe.GitURL, &pe.GitRef, &pe.SyncMode, &pe.RemotePath, &pe.RemoteOwner,
		&pe.Script, &pe.WorkDir, &pe.LastStatus, &lastDeploy, &pe.DeployCount, &cAt, &uAt,
	)
	if err != nil {
		return pe, err
	}
	pe.SSHCredIDs = decodeSSHCredIDs(sshIDsRaw, pe.SSHCredID)
	if len(pe.SSHCredIDs) > 0 {
		pe.SSHCredID = pe.SSHCredIDs[0]
	}
	pe.CreatedAt = time.Unix(cAt, 0)
	pe.UpdatedAt = time.Unix(uAt, 0)
	if lastDeploy.Valid {
		t := time.Unix(lastDeploy.Int64, 0)
		pe.LastDeployAt = &t
	}
	return pe, nil
}

func encodeSSHCredIDs(ids []string) string {
	ids = normalizeSSHCredIDs(ids)
	if len(ids) == 0 {
		return "[]"
	}
	b, err := json.Marshal(ids)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func decodeSSHCredIDs(raw, legacy string) []string {
	raw = strings.TrimSpace(raw)
	var ids []string
	if raw != "" && raw != "[]" {
		_ = json.Unmarshal([]byte(raw), &ids)
	}
	ids = normalizeSSHCredIDs(ids)
	if len(ids) == 0 {
		if legacy = strings.TrimSpace(legacy); legacy != "" {
			return []string{legacy}
		}
		return nil
	}
	return ids
}

func normalizeSSHCredIDs(ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	out := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func mergeSSHCredInput(ids []string, legacy string) []string {
	ids = normalizeSSHCredIDs(ids)
	if len(ids) > 0 {
		return ids
	}
	if legacy = strings.TrimSpace(legacy); legacy != "" {
		return []string{legacy}
	}
	return nil
}

func (s *Store) UpsertProjectEnv(in model.ProjectEnvInput) (model.ProjectEnv, error) {
	if in.ProjectID == "" || in.EnvID == "" {
		return model.ProjectEnv{}, fmtError("项目与环境不能为空")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return model.ProjectEnv{}, fmtError("发布任务名称不能为空")
	}
	if _, err := s.GetProject(in.ProjectID); err != nil {
		return model.ProjectEnv{}, err
	}
	if _, err := s.GetEnvironment(in.EnvID); err != nil {
		return model.ProjectEnv{}, err
	}

	syncMode := strings.ToLower(strings.TrimSpace(in.SyncMode))
	if syncMode == "" {
		syncMode = model.SyncModeNone
	}
	if syncMode != model.SyncModeNone && syncMode != model.SyncModeUpload {
		return model.ProjectEnv{}, fmtError("同步模式须为 none 或 upload")
	}
	gitCredID := strings.TrimSpace(in.GitCredID)
	gitURL := strings.TrimSpace(in.GitURL)
	gitRef := strings.TrimSpace(in.GitRef)
	remotePath := strings.TrimSpace(in.RemotePath)
	remoteOwner := strings.TrimSpace(in.RemoteOwner)
	script := strings.TrimSpace(in.Script)
	sshCredIDs := mergeSSHCredInput(in.SSHCredIDs, in.SSHCredID)
	sshCredID := ""
	if len(sshCredIDs) > 0 {
		sshCredID = sshCredIDs[0]
	}
	sshCredIDsJSON := encodeSSHCredIDs(sshCredIDs)

	needSSH := script != "" || syncMode == model.SyncModeUpload
	if needSSH {
		if len(sshCredIDs) == 0 {
			return model.ProjectEnv{}, fmtError("请选择至少一台 SSH 主机")
		}
		for _, id := range sshCredIDs {
			cr, err := s.GetCredential(id, false)
			if err == ErrNotFound {
				return model.ProjectEnv{}, fmtError("SSH 凭据不存在")
			}
			if err != nil {
				return model.ProjectEnv{}, err
			}
			if cr.Type != "ssh" {
				return model.ProjectEnv{}, fmtError("发布凭据须为 ssh 类型")
			}
			if strings.TrimSpace(cr.Host) == "" {
				return model.ProjectEnv{}, fmtError("SSH 主机凭据须填写主机地址（公共无主机凭据仅作认证池）")
			}
			if cr.EnvID != "" && cr.EnvID != in.EnvID {
				return model.ProjectEnv{}, fmtError("SSH 凭据须为公共凭据或属于所选环境")
			}
		}
	}

	if syncMode == model.SyncModeUpload {
		if gitCredID == "" {
			return model.ProjectEnv{}, fmtError("上传同步须选择 Git 认证凭据")
		}
		if err := validateGitRemoteURL(gitURL); err != nil {
			return model.ProjectEnv{}, err
		}
		// remotePath may be empty → runner expands to /tmp/depman-YYYYMMDDHHMM
		if remotePath != "" && !strings.HasPrefix(remotePath, "/") {
			return model.ProjectEnv{}, fmtError("远端路径须为绝对路径（以 / 开头），或留空使用默认")
		}
		if remoteOwner != "" && !remoteOwnerRe.MatchString(remoteOwner) {
			return model.ProjectEnv{}, fmtError("远端用户/属组格式：user、user:group 或 user.group（连接符仅 : 或 .）；留空默认 root:root")
		}
		if gitRef == "" {
			gitRef = "master"
		}
	} else {
		gitCredID = ""
		gitURL = ""
		gitRef = ""
		remotePath = ""
		remoteOwner = ""
		if script == "" {
			return model.ProjectEnv{}, fmtError("发布脚本不能为空（或改用 Git 上传同步）")
		}
	}

	if gitCredID != "" {
		gc, err := s.GetCredential(gitCredID, false)
		if err == ErrNotFound {
			return model.ProjectEnv{}, fmtError("Git 凭据不存在")
		}
		if err != nil {
			return model.ProjectEnv{}, err
		}
		if gc.Type != "git" {
			return model.ProjectEnv{}, fmtError("源凭据须为 git 类型")
		}
		if gc.EnvID != "" && gc.EnvID != in.EnvID {
			return model.ProjectEnv{}, fmtError("Git 凭据须为公共凭据或属于所选环境")
		}
	}

	now := nowUnix()
	id := strings.TrimSpace(in.ID)
	workDir := strings.TrimSpace(in.WorkDir)
	if id != "" {
		cur, err := s.GetProjectEnv(id)
		if err != nil {
			return cur, err
		}
		if cur.ProjectID != in.ProjectID {
			return cur, fmtError("不能更换所属项目")
		}
		_, err = s.db.Exec(`UPDATE project_envs SET env_id=?, name=?, ssh_cred_id=?, ssh_cred_ids=?, git_cred_id=?, git_url=?, git_ref=?, sync_mode=?, remote_path=?, remote_owner=?, script=?, work_dir=?, updated_at=? WHERE id=?`,
			in.EnvID, name, sshCredID, sshCredIDsJSON, gitCredID, gitURL, gitRef, syncMode, remotePath, remoteOwner, script, workDir, now, id)
		if err != nil {
			return cur, err
		}
		return s.GetProjectEnv(id)
	}
	pe := model.ProjectEnv{
		ID:          uuid.NewString(),
		ProjectID:   in.ProjectID,
		EnvID:       in.EnvID,
		Name:        name,
		SSHCredID:   sshCredID,
		SSHCredIDs:  sshCredIDs,
		GitCredID:   gitCredID,
		GitURL:      gitURL,
		GitRef:      gitRef,
		SyncMode:    syncMode,
		RemotePath:  remotePath,
		RemoteOwner: remoteOwner,
		Script:      script,
		WorkDir:     workDir,
		CreatedAt:   time.Unix(now, 0),
		UpdatedAt:   time.Unix(now, 0),
	}
	_, err := s.db.Exec(`INSERT INTO project_envs(id,project_id,env_id,name,ssh_cred_id,ssh_cred_ids,git_cred_id,git_url,git_ref,sync_mode,remote_path,remote_owner,script,work_dir,last_status,deploy_count,created_at,updated_at)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		pe.ID, pe.ProjectID, pe.EnvID, pe.Name, pe.SSHCredID, sshCredIDsJSON, pe.GitCredID, pe.GitURL, pe.GitRef, pe.SyncMode, pe.RemotePath, pe.RemoteOwner, pe.Script, pe.WorkDir, "", 0, now, now)
	return pe, err
}

func (s *Store) DeleteProjectEnv(id string) error {
	_, _ = s.db.Exec(`DELETE FROM deploy_jobs WHERE project_env_id=?`, id)
	res, err := s.db.Exec(`DELETE FROM project_envs WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) MarkProjectEnvDeploy(id, status string, at time.Time) error {
	_, err := s.db.Exec(`UPDATE project_envs SET last_status=?, last_deploy_at=?, updated_at=? WHERE id=?`,
		status, at.Unix(), nowUnix(), id)
	return err
}

// BumpDeployCount increments lifetime deploy counter for a publish task.
func (s *Store) BumpDeployCount(id string) error {
	_, err := s.db.Exec(`UPDATE project_envs SET deploy_count=deploy_count+1, updated_at=? WHERE id=?`, nowUnix(), id)
	return err
}

func validateGitRemoteURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fmtError("上传同步须填写完整仓库 URL")
	}
	if strings.HasPrefix(raw, "git@") {
		// git@host:group/repo.git
		parts := strings.SplitN(raw, ":", 2)
		if len(parts) != 2 || strings.Trim(parts[1], "/") == "" {
			return fmtError("仓库 URL 须含路径，如 git@host:group/repo.git")
		}
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmtError("仓库 URL 无效，请使用 http(s)://host/group/repo.git")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" && scheme != "ssh" {
		return fmtError("仓库 URL 仅支持 http / https / ssh")
	}
	if strings.Trim(u.Path, "/") == "" {
		return fmtError("仓库 URL 须含仓库路径，不能只填主机")
	}
	return nil
}
