package store

import (
	"path/filepath"
	"testing"

	"depman/internal/model"
)

func TestUpsertProjectEnvSyncUpload(t *testing.T) {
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
	env, err := st.CreateEnvironment(model.EnvironmentInput{Name: "bigdata", Kind: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	ssh, err := st.CreateCredential(model.CredentialInput{
		EnvID: env.ID, Name: "ssh1", Type: "ssh", Host: "172.27.244.236", Port: 5008, Username: "igo", Secret: "x",
	})
	if err != nil {
		t.Fatal(err)
	}
	git, err := st.CreateCredential(model.CredentialInput{
		EnvID: env.ID, Name: "repo", Type: "git", Host: "http://gitlab.example/group/app.git", Username: "u", Secret: "tok",
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = st.UpsertProjectEnv(model.ProjectEnvInput{
		ProjectID: p.ID, EnvID: env.ID, Name: "sync-pys",
		SSHCredID: ssh.ID, SyncMode: model.SyncModeUpload,
		GitCredID: git.ID, GitURL: "http://gitlab.example/group/app.git", RemotePath: "/tmp/pys",
	})
	if err != nil {
		t.Fatal(err)
	}
	list, err := st.ListProjectEnvs(p.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list=%v err=%v", list, err)
	}
	pe := list[0]
	if pe.SyncMode != model.SyncModeUpload || pe.GitRef != "master" || pe.RemotePath != "/tmp/pys" || pe.GitURL == "" {
		t.Fatalf("pe=%+v", pe)
	}
	if pe.Script != "" {
		t.Fatalf("expected empty script, got %q", pe.Script)
	}

	_, err = st.UpsertProjectEnv(model.ProjectEnvInput{
		ProjectID: p.ID, EnvID: env.ID, Name: "script-only",
		SSHCredID: ssh.ID, SyncMode: model.SyncModeNone,
	})
	if err == nil {
		t.Fatal("expected script required")
	}

	_, err = st.UpsertProjectEnv(model.ProjectEnvInput{
		ProjectID: p.ID, EnvID: env.ID, Name: "bad-url",
		SSHCredID: ssh.ID, SyncMode: model.SyncModeUpload,
		GitCredID: git.ID, GitURL: "http://gitlab.example.com", RemotePath: "/tmp/pys",
	})
	if err == nil {
		t.Fatal("expected reject host-only git URL")
	}

	_, err = st.UpsertProjectEnv(model.ProjectEnvInput{
		ProjectID: p.ID, EnvID: env.ID, Name: "rel-path",
		SSHCredID: ssh.ID, SyncMode: model.SyncModeUpload,
		GitCredID: git.ID, GitURL: "http://gitlab.example/group/app.git", RemotePath: "tmp/pys",
	})
	if err == nil {
		t.Fatal("expected reject relative remote path")
	}

	pe2, err := st.UpsertProjectEnv(model.ProjectEnvInput{
		ProjectID: p.ID, EnvID: env.ID, Name: "default-remote",
		SSHCredID: ssh.ID, SyncMode: model.SyncModeUpload,
		GitCredID: git.ID, GitURL: "http://gitlab.example/group/app.git", RemotePath: "",
	})
	if err != nil {
		t.Fatal(err)
	}
	if pe2.RemotePath != "" {
		t.Fatalf("expected empty remotePath for default, got %q", pe2.RemotePath)
	}
}

func TestValidateGitRemoteURL(t *testing.T) {
	if err := validateGitRemoteURL("http://gitlab.example/group/repo.git"); err != nil {
		t.Fatal(err)
	}
	if err := validateGitRemoteURL("http://gitlab.example.com"); err == nil {
		t.Fatal("expected host-only reject")
	}
	if err := validateGitRemoteURL("git@gitlab.example:group/repo.git"); err != nil {
		t.Fatal(err)
	}
}
