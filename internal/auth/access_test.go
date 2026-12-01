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

	mgrLegacy := model.SessionInfo{
		Role:       model.RoleManager,
		ProjectIDs: []string{"p1"},
		EnvIDs:     []string{"e1"},
	}
	if !CanAccessProjectEnv(mgrLegacy, "any", "p1", "e1") {
		t.Fatal("legacy project+env")
	}
	if CanAccessProjectEnv(mgrLegacy, "any", "p2", "e1") {
		t.Fatal("legacy wrong project")
	}
	if CanAccessProjectEnv(mgrLegacy, "any", "p1", "e2") {
		t.Fatal("legacy wrong env")
	}
}
