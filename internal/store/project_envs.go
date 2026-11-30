package store

import (
	"database/sql"
	"strings"
	"time"

	"github.com/google/uuid"

	"depman/internal/model"
)

const projectEnvSelect = `SELECT id, project_id, env_id, name, ssh_cred_id, git_cred_id, git_ref, sync_mode, remote_path, script, work_dir, last_status, last_deploy_at, deploy_count, created_at, updated_at FROM project_envs`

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
	err := row.Scan(
		&pe.ID, &pe.ProjectID, &pe.EnvID, &pe.Name,
		&pe.SSHCredID, &pe.GitCredID, &pe.GitRef, &pe.SyncMode, &pe.RemotePath,
		&pe.Script, &pe.WorkDir, &pe.LastStatus, &lastDeploy, &pe.DeployCount, &cAt, &uAt,
	)
	if err != nil {
		return pe, err
	}
	pe.CreatedAt = time.Unix(cAt, 0)
	pe.UpdatedAt = time.Unix(uAt, 0)
	if lastDeploy.Valid {
		t := time.Unix(lastDeploy.Int64, 0)
		pe.LastDeployAt = &t
	}
	return pe, nil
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
	gitRef := strings.TrimSpace(in.GitRef)
	remotePath := strings.TrimSpace(in.RemotePath)
	script := strings.TrimSpace(in.Script)
	sshCredID := strings.TrimSpace(in.SSHCredID)

	needSSH := script != "" || syncMode == model.SyncModeUpload
	if needSSH {
		if sshCredID == "" {
			return model.ProjectEnv{}, fmtError("请选择 SSH 凭据")
		}
		cr, err := s.GetCredential(sshCredID, false)
		if err == ErrNotFound {
			return model.ProjectEnv{}, fmtError("SSH 凭据不存在")
		}
		if err != nil {
			return model.ProjectEnv{}, err
		}
		if cr.Type != "ssh" {
			return model.ProjectEnv{}, fmtError("发布凭据须为 ssh 类型")
		}
		if cr.EnvID != "" && cr.EnvID != in.EnvID {
			return model.ProjectEnv{}, fmtError("SSH 凭据须为公共凭据或属于所选环境")
		}
	}

	if syncMode == model.SyncModeUpload {
		if gitCredID == "" {
			return model.ProjectEnv{}, fmtError("上传同步须选择 Git 凭据")
		}
		if remotePath == "" {
			return model.ProjectEnv{}, fmtError("上传同步须填写远端路径")
		}
		if gitRef == "" {
			gitRef = "master"
		}
	} else {
		gitCredID = ""
		gitRef = ""
		remotePath = ""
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
		_, err = s.db.Exec(`UPDATE project_envs SET env_id=?, name=?, ssh_cred_id=?, git_cred_id=?, git_ref=?, sync_mode=?, remote_path=?, script=?, work_dir=?, updated_at=? WHERE id=?`,
			in.EnvID, name, sshCredID, gitCredID, gitRef, syncMode, remotePath, script, workDir, now, id)
		if err != nil {
			return cur, err
		}
		return s.GetProjectEnv(id)
	}
	pe := model.ProjectEnv{
		ID:         uuid.NewString(),
		ProjectID:  in.ProjectID,
		EnvID:      in.EnvID,
		Name:       name,
		SSHCredID:  sshCredID,
		GitCredID:  gitCredID,
		GitRef:     gitRef,
		SyncMode:   syncMode,
		RemotePath: remotePath,
		Script:     script,
		WorkDir:    workDir,
		CreatedAt:  time.Unix(now, 0),
		UpdatedAt:  time.Unix(now, 0),
	}
	_, err := s.db.Exec(`INSERT INTO project_envs(id,project_id,env_id,name,ssh_cred_id,git_cred_id,git_ref,sync_mode,remote_path,script,work_dir,last_status,deploy_count,created_at,updated_at)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		pe.ID, pe.ProjectID, pe.EnvID, pe.Name, pe.SSHCredID, pe.GitCredID, pe.GitRef, pe.SyncMode, pe.RemotePath, pe.Script, pe.WorkDir, "", 0, now, now)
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
