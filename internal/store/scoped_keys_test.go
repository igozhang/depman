package store

import (
	"path/filepath"
	"testing"
	"time"

	"depman/internal/model"
)

func TestCreateScopedKeyByTasks(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "t.db"), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	p, err := st.CreateProject(model.ProjectInput{Name: "p1"})
	if err != nil {
		t.Fatal(err)
	}
	env, err := st.CreateEnvironment(model.EnvironmentInput{Name: "e1", Kind: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	ssh, err := st.CreateCredential(model.CredentialInput{
		EnvID: env.ID, Name: "ssh", Type: "ssh", Host: "10.0.0.1", Port: 22, Username: "u", Secret: "k",
	})
	if err != nil {
		t.Fatal(err)
	}
	pe, err := st.UpsertProjectEnv(model.ProjectEnvInput{
		ProjectID: p.ID, EnvID: env.ID, Name: "task-a",
		SSHCredIDs: []string{ssh.ID}, Script: "echo 1",
	})
	if err != nil {
		t.Fatal(err)
	}

	k, err := st.CreateScopedKey(model.ScopedKeyInput{
		Label: "mgr", ProjectEnvIDs: []string{pe.ID},
	}, "super")
	if err != nil {
		t.Fatal(err)
	}
	if len(k.ProjectEnvIDs) != 1 || k.ProjectEnvIDs[0] != pe.ID {
		t.Fatalf("peids=%v", k.ProjectEnvIDs)
	}
	if len(k.ProjectIDs) != 1 || k.ProjectIDs[0] != p.ID {
		t.Fatalf("pids=%v", k.ProjectIDs)
	}
	if len(k.EnvIDs) != 1 || k.EnvIDs[0] != env.ID {
		t.Fatalf("eids=%v", k.EnvIDs)
	}
	// 未传 ttlHours → 默认 1h
	wantExp := k.CreatedAt.Add(time.Hour)
	if d := k.ExpiresAt.Sub(wantExp); d > time.Second || d < -time.Second {
		t.Fatalf("default ttl: exp=%v want~%v", k.ExpiresAt, wantExp)
	}

	ok, _, label, pids, eids, peIDs := st.LookupScopedKey(k.PlainKey)
	if !ok || label != "mgr" || len(peIDs) != 1 || peIDs[0] != pe.ID {
		t.Fatalf("lookup ok=%v label=%s pe=%v p=%v e=%v", ok, label, peIDs, pids, eids)
	}

	_, err = st.CreateScopedKey(model.ScopedKeyInput{Label: "empty"}, "super")
	if err == nil {
		t.Fatal("expected require at least one task")
	}
}

func TestNormalizeScopedTTLHours(t *testing.T) {
	if NormalizeScopedTTLHours(0) != 1 || NormalizeScopedTTLHours(-3) != 1 {
		t.Fatal("default")
	}
	if NormalizeScopedTTLHours(2) != 2 {
		t.Fatal("passthrough")
	}
	if NormalizeScopedTTLHours(4320) != 4320 {
		t.Fatal("max passthrough")
	}
	if NormalizeScopedTTLHours(99999) != 4320 {
		t.Fatal("max clamp")
	}
}
