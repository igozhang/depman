package auth

import (
	"testing"

	"depman/internal/model"
)

func TestCanAccessProjectEnv(t *testing.T) {
	super := model.SessionInfo{Role: model.RoleSuper}
	if !CanAccessProjectEnv(super, "pe1", "p1", "e1") {
		t.Fatal("super")
	}

	mgrTasks := model.SessionInfo{
		Role:          model.RoleManager,
		ProjectIDs:    []string{"p1"},
		EnvIDs:        []string{"e1"},
		ProjectEnvIDs: []string{"pe1", "pe2"},
	}
	if !CanAccessProjectEnv(mgrTasks, "pe1", "p1", "e1") {
		t.Fatal("allowed task")
	}
	if CanAccessProjectEnv(mgrTasks, "pe9", "p1", "e1") {
		t.Fatal("other task must deny even same project/env")
	}

	// 无任务快照：一律拒绝（不再按 project+env 自动扩权）
	mgrLegacy := model.SessionInfo{
		Role:       model.RoleManager,
		ProjectIDs: []string{"p1"},
		EnvIDs:     []string{"e1"},
	}
	if CanAccessProjectEnv(mgrLegacy, "any", "p1", "e1") {
		t.Fatal("legacy without projectEnvIds must deny")
	}
}

func TestCanAccessProject(t *testing.T) {
	super := model.SessionInfo{Role: model.RoleSuper}
	if !CanAccessProject(super, "p1") {
		t.Fatal("super")
	}
	mgr := model.SessionInfo{Role: model.RoleManager, ProjectIDs: []string{"p1"}}
	if !CanAccessProject(mgr, "p1") {
		t.Fatal("allowed project")
	}
	if CanAccessProject(mgr, "p2") {
		t.Fatal("other project")
	}
	empty := model.SessionInfo{Role: model.RoleManager}
	if CanAccessProject(empty, "p1") {
		t.Fatal("empty projectIds must deny")
	}
}

func TestCanAccessEnv(t *testing.T) {
	super := model.SessionInfo{Role: model.RoleSuper}
	if !CanAccessEnv(super, "e1") {
		t.Fatal("super")
	}
	mgr := model.SessionInfo{Role: model.RoleManager, EnvIDs: []string{"e1"}}
	if !CanAccessEnv(mgr, "e1") {
		t.Fatal("allowed env")
	}
	if CanAccessEnv(mgr, "e2") {
		t.Fatal("other env")
	}
	if !CanAccessEnv(mgr, "") {
		t.Fatal("shared cred env")
	}
	empty := model.SessionInfo{Role: model.RoleManager}
	if CanAccessEnv(empty, "e1") {
		t.Fatal("empty envIds must deny")
	}
}

