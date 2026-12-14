package write

import (
	"context"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"depman/internal/api/middleware"
	"depman/internal/api/respond"
	"depman/internal/appconn"
	"depman/internal/auth"
	"depman/internal/cache"
	"depman/internal/deploy"
	"depman/internal/hostfile"
	"depman/internal/model"
	"depman/internal/store"
)

type Handler struct {
	Store  *store.Store
	Runner *deploy.Runner
	Auth   *auth.Service
	Cache  *cache.DiskStore
}

func (h *Handler) CreateProject(c *gin.Context) {
	if !auth.IsSuper(middleware.Session(c)) {
		respond.Forbidden(c, "需要项目超管权限")
		return
	}
	var in model.ProjectInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respond.BadRequest(c, "bad json")
		return
	}
	p, err := h.Store.CreateProject(in)
	if err != nil {
		if store.IsValidation(err) {
			respond.BadRequest(c, err.Error())
			return
		}
		respond.Internal(c, err.Error())
		return
	}
	respond.OK(c, p)
}

func (h *Handler) UpdateProject(c *gin.Context) {
	if !auth.IsSuper(middleware.Session(c)) {
		respond.Forbidden(c, "需要项目超管权限")
		return
	}
	var in model.ProjectInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respond.BadRequest(c, "bad json")
		return
	}
	p, err := h.Store.UpdateProject(c.Param("id"), in)
	if err == store.ErrNotFound {
		respond.NotFound(c, "项目不存在")
		return
	}
	if err != nil {
		respond.Internal(c, err.Error())
		return
	}
	respond.OK(c, p)
}

func (h *Handler) DeleteProject(c *gin.Context) {
	if !auth.IsSuper(middleware.Session(c)) {
		respond.Forbidden(c, "需要项目超管权限")
		return
	}
	if err := h.Store.DeleteProject(c.Param("id")); err == store.ErrNotFound {
		respond.NotFound(c, "项目不存在")
		return
	} else if err != nil {
		respond.Internal(c, err.Error())
		return
	}
	respond.OK(c, gin.H{"ok": true})
}

func (h *Handler) CreateEnvironment(c *gin.Context) {
	if !auth.IsSuper(middleware.Session(c)) {
		respond.Forbidden(c, "需要项目超管权限")
		return
	}
	var in model.EnvironmentInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respond.BadRequest(c, "bad json")
		return
	}
	e, err := h.Store.CreateEnvironment(in)
	if err != nil {
		if store.IsValidation(err) {
			respond.BadRequest(c, err.Error())
			return
		}
		respond.Internal(c, err.Error())
		return
	}
	respond.OK(c, e)
}

func (h *Handler) UpdateEnvironment(c *gin.Context) {
	if !auth.IsSuper(middleware.Session(c)) {
		respond.Forbidden(c, "需要项目超管权限")
		return
	}
	var in model.EnvironmentInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respond.BadRequest(c, "bad json")
		return
	}
	e, err := h.Store.UpdateEnvironment(c.Param("id"), in)
	if err == store.ErrNotFound {
		respond.NotFound(c, "环境不存在")
		return
	}
	if err != nil {
		if store.IsValidation(err) {
			respond.BadRequest(c, err.Error())
			return
		}
		respond.Internal(c, err.Error())
		return
	}
	respond.OK(c, e)
}

func (h *Handler) DeleteEnvironment(c *gin.Context) {
	if !auth.IsSuper(middleware.Session(c)) {
		respond.Forbidden(c, "需要项目超管权限")
		return
	}
	if err := h.Store.DeleteEnvironment(c.Param("id")); err == store.ErrNotFound {
		respond.NotFound(c, "环境不存在")
		return
	} else if err != nil {
		respond.Internal(c, err.Error())
		return
	}
	respond.OK(c, gin.H{"ok": true})
}

func (h *Handler) CreateCredential(c *gin.Context) {
	info := middleware.Session(c)
	if !auth.IsSuper(info) {
		respond.Forbidden(c, "需要项目超管权限")
		return
	}
	var in model.CredentialInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respond.BadRequest(c, "bad json")
		return
	}
	cr, err := h.Store.CreateCredential(in)
	if err != nil {
		if store.IsValidation(err) || err == store.ErrNotFound {
			respond.BadRequest(c, err.Error())
			return
		}
		respond.Internal(c, err.Error())
		return
	}
	respond.OK(c, cr)
}

func (h *Handler) UpdateCredential(c *gin.Context) {
	if !auth.IsSuper(middleware.Session(c)) {
		respond.Forbidden(c, "需要项目超管权限")
		return
	}
	var in model.CredentialInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respond.BadRequest(c, "bad json")
		return
	}
	cr, err := h.Store.UpdateCredential(c.Param("id"), in)
	if err == store.ErrNotFound {
		respond.NotFound(c, "凭据不存在")
		return
	}
	if err != nil {
		if store.IsValidation(err) || err == store.ErrNotFound {
			respond.BadRequest(c, err.Error())
			return
		}
		respond.Internal(c, err.Error())
		return
	}
	respond.OK(c, cr)
}

func (h *Handler) DeleteCredential(c *gin.Context) {
	if !auth.IsSuper(middleware.Session(c)) {
		respond.Forbidden(c, "需要项目超管权限")
		return
	}
	if err := h.Store.DeleteCredential(c.Param("id")); err == store.ErrNotFound {
		respond.NotFound(c, "凭据不存在")
		return
	} else if err != nil {
		if store.IsValidation(err) {
			respond.BadRequest(c, err.Error())
			return
		}
		respond.Internal(c, err.Error())
		return
	}
	respond.OK(c, gin.H{"ok": true})
}

func (h *Handler) syncHostResolves(c *gin.Context) bool {
	if err := hostfile.SyncFromStore(h.Store); err != nil {
		respond.Internal(c, "已保存，但写入 Pod hosts 失败："+err.Error())
		return false
	}
	return true
}

func (h *Handler) CreateHostResolve(c *gin.Context) {
	if !auth.IsSuper(middleware.Session(c)) {
		respond.Forbidden(c, "需要项目超管权限")
		return
	}
	var in model.HostResolveInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respond.BadRequest(c, "bad json")
		return
	}
	item, err := h.Store.CreateHostResolve(in)
	if err != nil {
		if store.IsValidation(err) {
			respond.BadRequest(c, err.Error())
			return
		}
		respond.Internal(c, err.Error())
		return
	}
	if !h.syncHostResolves(c) {
		return
	}
	respond.OK(c, item)
}

func (h *Handler) UpdateHostResolve(c *gin.Context) {
	if !auth.IsSuper(middleware.Session(c)) {
		respond.Forbidden(c, "需要项目超管权限")
		return
	}
	var in model.HostResolveInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respond.BadRequest(c, "bad json")
		return
	}
	item, err := h.Store.UpdateHostResolve(c.Param("id"), in)
	if err == store.ErrNotFound {
		respond.NotFound(c, "解析不存在")
		return
	}
	if err != nil {
		if store.IsValidation(err) {
			respond.BadRequest(c, err.Error())
			return
		}
		respond.Internal(c, err.Error())
		return
	}
	if !h.syncHostResolves(c) {
		return
	}
	respond.OK(c, item)
}

func (h *Handler) DeleteHostResolve(c *gin.Context) {
	if !auth.IsSuper(middleware.Session(c)) {
		respond.Forbidden(c, "需要项目超管权限")
		return
	}
	if err := h.Store.DeleteHostResolve(c.Param("id")); err == store.ErrNotFound {
		respond.NotFound(c, "解析不存在")
		return
	} else if err != nil {
		respond.Internal(c, err.Error())
		return
	}
	if !h.syncHostResolves(c) {
		return
	}
	respond.OK(c, gin.H{"ok": true})
}

func (h *Handler) UpsertProjectEnv(c *gin.Context) {
	info := middleware.Session(c)
	var in model.ProjectEnvInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respond.BadRequest(c, "bad json")
		return
	}
	if !auth.IsSuper(info) {
		if info.Role != model.RoleManager {
			respond.Forbidden(c, "需要登录后操作")
			return
		}
		// 项目管理：仅可编辑已授权任务，不可新建（含复制）
		if strings.TrimSpace(in.ID) == "" {
			respond.Forbidden(c, "项目管理不可添加发布任务")
			return
		}
		existing, err := h.Store.GetProjectEnv(in.ID)
		if err == store.ErrNotFound {
			respond.NotFound(c, "发布任务不存在")
			return
		}
		if err != nil {
			respond.Internal(c, err.Error())
			return
		}
		if !auth.CanAccessProjectEnv(info, existing.ID, existing.ProjectID, existing.EnvID) {
			respond.Forbidden(c, "无权编辑该发布任务")
			return
		}
		// 防止挪到未授权项目
		in.ProjectID = existing.ProjectID
	}
	if !auth.CanAccessEnv(info, in.EnvID) {
		respond.Forbidden(c, "无权操作该环境")
		return
	}
	pe, err := h.Store.UpsertProjectEnv(in)
	if err != nil {
		if store.IsValidation(err) || err == store.ErrNotFound {
			respond.BadRequest(c, err.Error())
			return
		}
		respond.Internal(c, err.Error())
		return
	}
	respond.OK(c, pe)
}

func (h *Handler) DeleteProjectEnv(c *gin.Context) {
	if !auth.IsSuper(middleware.Session(c)) {
		respond.Forbidden(c, "需要项目超管权限")
		return
	}
	if err := h.Store.DeleteProjectEnv(c.Param("id")); err == store.ErrNotFound {
		respond.NotFound(c, "不存在")
		return
	} else if err != nil {
		respond.Internal(c, err.Error())
		return
	}
	respond.OK(c, gin.H{"ok": true})
}

func (h *Handler) Deploy(c *gin.Context) {
	info := middleware.Session(c)
	var in model.DeployInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respond.BadRequest(c, "bad json")
		return
	}
	pe, err := h.Store.GetProjectEnv(in.ProjectEnvID)
	if err == store.ErrNotFound {
		respond.NotFound(c, "发布任务不存在")
		return
	}
	if err != nil {
		respond.Internal(c, err.Error())
		return
	}
	if !auth.CanAccessProjectEnv(info, pe.ID, pe.ProjectID, pe.EnvID) {
		respond.Forbidden(c, "无权发布该任务")
		return
	}
	syncMode := strings.ToLower(strings.TrimSpace(pe.SyncMode))
	if syncMode == "" {
		syncMode = model.SyncModeNone
	}
	if syncMode == model.SyncModeNone && strings.TrimSpace(pe.Script) == "" {
		respond.BadRequest(c, "未配置发布脚本")
		return
	}
	if syncMode == model.SyncModeUpload &&
		(strings.TrimSpace(pe.GitCredID) == "" || strings.TrimSpace(pe.GitURL) == "") {
		respond.BadRequest(c, "上传同步须配置仓库 URL 与 Git 认证凭据")
		return
	}
	if h.Runner == nil {
		respond.Internal(c, "deploy runner not configured")
		return
	}
	job, err := h.Runner.Enqueue(pe, info.Label)
	if err != nil {
		respond.Internal(c, err.Error())
		return
	}
	respond.OK(c, job)
}

func (h *Handler) TestSSH(c *gin.Context) {
	h.pingCred(c, "ssh")
}

// PingConnector probes git / harbor / ssh / api(rancher) credentials.
func (h *Handler) PingConnector(c *gin.Context) {
	h.pingCred(c, "")
}

func (h *Handler) pingCred(c *gin.Context, requireType string) {
	info := middleware.Session(c)
	var body struct {
		CredID string `json:"credId"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.CredID == "" {
		respond.BadRequest(c, "credId required")
		return
	}
	cred, secret, err := h.Store.ResolveAuth(body.CredID)
	if err == store.ErrNotFound {
		respond.NotFound(c, "凭据不存在")
		return
	}
	if err != nil {
		if store.IsValidation(err) {
			respond.BadRequest(c, err.Error())
			return
		}
		respond.Internal(c, err.Error())
		return
	}
	if requireType != "" && cred.Type != requireType {
		respond.BadRequest(c, "仅 "+requireType+" 凭据可测试连通")
		return
	}
	if strings.TrimSpace(cred.Host) == "" {
		respond.BadRequest(c, "主机/地址不能为空")
		return
	}
	if !auth.CanAccessEnv(info, cred.EnvID) {
		respond.Forbidden(c, "无权使用该凭据")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	res := appconn.PingCredential(ctx, cred, secret)
	if !res.OK && ctx.Err() != nil {
		res.Message = "超时（5s）"
	}
	respond.OK(c, res)
}

func (h *Handler) CreateScopedKey(c *gin.Context) {
	if !auth.IsSuper(middleware.Session(c)) {
		respond.Forbidden(c, "需要项目超管权限")
		return
	}
	var in model.ScopedKeyInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respond.BadRequest(c, "bad json")
		return
	}
	k, err := h.Store.CreateScopedKeyChecked(in, "super", h.Auth)
	if err != nil {
		if store.IsValidation(err) {
			respond.BadRequest(c, err.Error())
			return
		}
		respond.Internal(c, err.Error())
		return
	}
	respond.OK(c, k)
}

func (h *Handler) DeleteScopedKey(c *gin.Context) {
	if !auth.IsSuper(middleware.Session(c)) {
		respond.Forbidden(c, "需要项目超管权限")
		return
	}
	id := c.Param("id")
	plain, _ := h.Store.PlainScopedKey(id) // best-effort；撤销会话用
	if err := h.Store.DeleteScopedKey(id); err == store.ErrNotFound {
		respond.NotFound(c, "不存在")
		return
	} else if err != nil {
		respond.Internal(c, err.Error())
		return
	}
	if plain != "" && h.Auth != nil {
		h.Auth.RevokeSessionsForKey(plain)
	}
	respond.OK(c, gin.H{"ok": true})
}

func (h *Handler) CopyScopedKey(c *gin.Context) {
	if !auth.IsSuper(middleware.Session(c)) {
		respond.Forbidden(c, "需要项目超管权限")
		return
	}
	plain, err := h.Store.PlainScopedKey(c.Param("id"))
	if err == store.ErrNotFound {
		respond.NotFound(c, "不可复制或已失效")
		return
	}
	if err != nil {
		respond.Internal(c, err.Error())
		return
	}
	respond.OK(c, gin.H{"plainKey": plain})
}
