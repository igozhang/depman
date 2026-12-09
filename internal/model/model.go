package model

import "time"

type APIResponse struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// RoleSuper = site igokey; RoleManager = scoped project key.
const (
	RoleSuper   = "super"
	RoleManager = "manager"
)

type Project struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type ProjectInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type Environment struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Kind        string    `json:"kind"` // dev | uat | pro
	Description string    `json:"description"`
	Tags        []string  `json:"tags"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type EnvironmentInput struct {
	Name        string   `json:"name"`
	Kind        string   `json:"kind"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

type Tag struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

// Credential types: git | harbor | ssh | api
// EnvID empty = shared pool; non-empty = belongs to that environment.
// AuthCredID optionally references a shared (public) credential for username/secret.
type Credential struct {
	ID         string    `json:"id"`
	EnvID      string    `json:"envId"`
	Name       string    `json:"name"`
	Type       string    `json:"type"`
	Host       string    `json:"host"`
	Port       int       `json:"port,omitempty"`
	Username   string    `json:"username"`
	SecretSet  bool      `json:"secretSet"`
	Secret     string    `json:"secret,omitempty"` // only when reveal=1 and authorized
	Extra      string    `json:"extra,omitempty"`  // JSON extras (repo path, etc.)
	AuthCredID string    `json:"authCredId,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type CredentialInput struct {
	EnvID      string `json:"envId"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	Secret     string `json:"secret"`
	Extra      string `json:"extra"`
	AuthCredID string `json:"authCredId"`
}

// HostResolve is a hostname → IP mapping applied into every depman Pod (/etc/hosts).
type HostResolve struct {
	ID        string    `json:"id"`
	Hostname  string    `json:"hostname"`
	IP        string    `json:"ip"`
	Note      string    `json:"note,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type HostResolveInput struct {
	Hostname string `json:"hostname"`
	IP       string `json:"ip"`
	Note     string `json:"note"`
}

// Sync modes for ProjectEnv: none = SSH script only; upload = git fetch then SFTP push.
const (
	SyncModeNone   = "none"
	SyncModeUpload = "upload"
)

type ProjectEnv struct {
	ID           string     `json:"id"`
	ProjectID    string     `json:"projectId"`
	EnvID        string     `json:"envId"`
	Name         string     `json:"name"` // 发布任务名；可与环境一对多
	SSHCredID    string     `json:"sshCredId,omitempty"`  // 兼容：首台主机；优先读 SSHCredIDs
	SSHCredIDs   []string   `json:"sshCredIds,omitempty"` // 多台 SSH 主机（环境凭据）
	GitCredID    string     `json:"gitCredId,omitempty"`  // auth for git (shared host-only OK)
	GitURL       string     `json:"gitUrl,omitempty"`     // full clone URL; required for upload sync
	GitRef       string     `json:"gitRef,omitempty"`      // branch/tag; default master when syncing
	SyncMode     string     `json:"syncMode,omitempty"`    // none | upload
	RemotePath   string     `json:"remotePath,omitempty"`  // remote dir for upload sync
	RemoteOwner  string     `json:"remoteOwner,omitempty"` // user / user:group / user.group; empty → root:root at deploy
	Script       string     `json:"script"`
	WorkDir      string     `json:"workDir,omitempty"` // remote cd for script
	LastStatus   string     `json:"lastStatus,omitempty"` // idle | running | ok | warn | failed
	LastDeployAt *time.Time `json:"lastDeployAt,omitempty"`
	DeployCount  int        `json:"deployCount"` // 累计发布次数（含已清理的历史）
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

type ProjectEnvInput struct {
	ID         string   `json:"id,omitempty"` // 有则更新，无则新建（不再按 project+env 唯一）
	ProjectID  string   `json:"projectId"`
	EnvID      string   `json:"envId"`
	Name       string   `json:"name"`
	SSHCredID  string   `json:"sshCredId"`  // 兼容单选
	SSHCredIDs []string `json:"sshCredIds"` // 多选主机
	GitCredID  string   `json:"gitCredId"`
	GitURL     string   `json:"gitUrl"`
	GitRef     string   `json:"gitRef"`
	SyncMode    string   `json:"syncMode"`
	RemotePath  string   `json:"remotePath"`
	RemoteOwner string   `json:"remoteOwner"`
	Script      string   `json:"script"`
	WorkDir     string   `json:"workDir"`
}

type ProjectCapsule struct {
	Project
	EnvCount       int        `json:"envCount"`
	LastStatus     string     `json:"lastStatus,omitempty"`
	LastDeployAt   *time.Time `json:"lastDeployAt,omitempty"`
	LastEnvName    string     `json:"lastEnvName,omitempty"`
}

type ScopedKey struct {
	ID             string    `json:"id"`
	Label          string    `json:"label"`
	KeyHint        string    `json:"keyHint"` // first 2 + **** + last 2, never full after create
	ProjectIDs    []string  `json:"projectIds"`              // 由所选任务推导的项目快照
	EnvIDs        []string  `json:"envIds"`                  // 由所选任务推导的环境快照
	ProjectEnvIDs []string  `json:"projectEnvIds,omitempty"` // 签发时勾选的发布任务快照（鉴权主字段）
	ExpiresAt     time.Time `json:"expiresAt"`
	CreatedAt     time.Time `json:"createdAt"`
	CreatedBy     string    `json:"createdBy"`
	PlainKey      string    `json:"plainKey,omitempty"` // only on create response
}

type ScopedKeyInput struct {
	Label         string   `json:"label"`
	ProjectEnvIDs []string `json:"projectEnvIds"` // 必选：发布任务快照；项目/环境由服务端推导
	TTLHours      int      `json:"ttlHours"`      // 默认 1，最长 4320（半年，按 30 天×6）；≤0 按默认
}

type DeployJob struct {
	ID          string     `json:"id"`
	ProjectID   string     `json:"projectId"`
	EnvID       string     `json:"envId"`
	ProjectEnvID string    `json:"projectEnvId"`
	Status      string     `json:"status"` // pending | running | ok | warn | failed
	Script      string     `json:"script"`
	LogTail     string     `json:"logTail,omitempty"`
	Error       string     `json:"error,omitempty"`
	StartedAt   *time.Time `json:"startedAt,omitempty"`
	FinishedAt  *time.Time `json:"finishedAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	CreatedBy   string     `json:"createdBy"`
}

type DeployInput struct {
	ProjectEnvID string `json:"projectEnvId"`
}

type SessionInfo struct {
	Role          string   `json:"role"`
	ProjectIDs    []string `json:"projectIds"`              // 始终下发，避免前端缓存缺字段
	EnvIDs        []string `json:"envIds"`                  // 始终下发
	ProjectEnvIDs []string `json:"projectEnvIds"`           // 任务快照；始终下发（可为空数组）
	Label         string   `json:"label,omitempty"`
}
