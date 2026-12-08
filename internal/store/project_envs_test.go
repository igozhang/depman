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
		SSHCredIDs: []string{ssh.ID}, SyncMode: model.SyncModeUpload,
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
	if len(pe.SSHCredIDs) != 1 || pe.SSHCredIDs[0] != ssh.ID || pe.SSHCredID != ssh.ID {
		t.Fatalf("ssh ids=%v legacy=%s", pe.SSHCredIDs, pe.SSHCredID)
	}

	_, err = st.UpsertProjectEnv(model.ProjectEnvInput{
		ProjectID: p.ID, EnvID: env.ID, Name: "script-only",
		SSHCredIDs: []string{ssh.ID}, SyncMode: model.SyncModeNone,
	})
	if err == nil {
		t.Fatal("expected script required")
	}

	_, err = st.UpsertProjectEnv(model.ProjectEnvInput{
		ProjectID: p.ID, EnvID: env.ID, Name: "bad-url",
		SSHCredIDs: []string{ssh.ID}, SyncMode: model.SyncModeUpload,
		GitCredID: git.ID, GitURL: "http://gitlab.example.com", RemotePath: "/tmp/pys",
	})
	if err == nil {
		t.Fatal("expected reject host-only git URL")
	}

	_, err = st.UpsertProjectEnv(model.ProjectEnvInput{
		ProjectID: p.ID, EnvID: env.ID, Name: "rel-path",
		SSHCredIDs: []string{ssh.ID}, SyncMode: model.SyncModeUpload,
		GitCredID: git.ID, GitURL: "http://gitlab.example/group/app.git", RemotePath: "tmp/pys",
	})
	if err == nil {
		t.Fatal("expected reject relative remote path")
	}

	pe2, err := st.UpsertProjectEnv(model.ProjectEnvInput{
		ProjectID: p.ID, EnvID: env.ID, Name: "default-remote",
		SSHCredIDs: []string{ssh.ID}, SyncMode: model.SyncModeUpload,
		GitCredID: git.ID, GitURL: "http://gitlab.example/group/app.git", RemotePath: "",
	})
	if err != nil {
		t.Fatal(err)
	}
	if pe2.RemotePath != "" {
		t.Fatalf("expected empty remotePath for default, got %q", pe2.RemotePath)
	}

	pe3, err := st.UpsertProjectEnv(model.ProjectEnvInput{
		ProjectID: p.ID, EnvID: env.ID, Name: "with-owner",
		SSHCredIDs: []string{ssh.ID}, SyncMode: model.SyncModeUpload,
		GitCredID: git.ID, GitURL: "http://gitlab.example/group/app.git",
		RemotePath: "/tmp/pys", RemoteOwner: "www-data:1000",
	})
	if err != nil {
		t.Fatal(err)
	}
	if pe3.RemoteOwner != "www-data:1000" {
		t.Fatalf("remoteOwner=%q", pe3.RemoteOwner)
	}

	peDot, err := st.UpsertProjectEnv(model.ProjectEnvInput{
		ProjectID: p.ID, EnvID: env.ID, Name: "dot-owner",
		SSHCredIDs: []string{ssh.ID}, SyncMode: model.SyncModeUpload,
		GitCredID: git.ID, GitURL: "http://gitlab.example/group/app.git",
		RemotePath: "/tmp/pys", RemoteOwner: "userroot.userroot",
	})
	if err != nil {
		t.Fatal(err)
	}
	if peDot.RemoteOwner != "userroot.userroot" {
		t.Fatalf("dot remoteOwner=%q", peDot.RemoteOwner)
	}

	_, err = st.UpsertProjectEnv(model.ProjectEnvInput{
		ProjectID: p.ID, EnvID: env.ID, Name: "bad-owner",
		SSHCredIDs: []string{ssh.ID}, SyncMode: model.SyncModeUpload,
		GitCredID: git.ID, GitURL: "http://gitlab.example/group/app.git",
		RemotePath: "/tmp/pys", RemoteOwner: "bad owner!",
	})
	if err == nil {
		t.Fatal("expected reject invalid remote owner")
	}

	_, err = st.UpsertProjectEnv(model.ProjectEnvInput{
		ProjectID: p.ID, EnvID: env.ID, Name: "bad-owner-multi",
		SSHCredIDs: []string{ssh.ID}, SyncMode: model.SyncModeUpload,
		GitCredID: git.ID, GitURL: "http://gitlab.example/group/app.git",
		RemotePath: "/tmp/pys", RemoteOwner: "a:b:c",
	})
	if err == nil {
		t.Fatal("expected reject multi-separator remote owner")
	}
}

func TestUpsertProjectEnvMultiSSH(t *testing.T) {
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
	sharedAuth, err := st.CreateCredential(model.CredentialInput{
		Name: "igo-ssh", Type: "ssh", Port: 5008, Username: "igo", Secret: "pw",
	})
	if err != nil {
		t.Fatal(err)
	}
	if sharedAuth.Host != "" || sharedAuth.Port != 5008 {
		t.Fatalf("shared auth=%+v", sharedAuth)
	}
	h1, err := st.CreateCredential(model.CredentialInput{
		EnvID: env.ID, Name: "236", Type: "ssh", Host: "172.27.244.236", Port: 5008, AuthCredID: sharedAuth.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	h2, err := st.CreateCredential(model.CredentialInput{
		EnvID: env.ID, Name: "237", Type: "ssh", Host: "172.27.244.237", Port: 5008, AuthCredID: sharedAuth.ID,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = st.UpsertProjectEnv(model.ProjectEnvInput{
		ProjectID: p.ID, EnvID: env.ID, Name: "all-hosts",
		SSHCredIDs: []string{h1.ID, h2.ID}, Script: "hostname",
	})
	if err != nil {
		t.Fatal(err)
	}
	list, err := st.ListProjectEnvs(p.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list=%v err=%v", list, err)
	}
	if len(list[0].SSHCredIDs) != 2 {
		t.Fatalf("want 2 hosts, got %v", list[0].SSHCredIDs)
	}

	_, err = st.UpsertProjectEnv(model.ProjectEnvInput{
		ProjectID: p.ID, EnvID: env.ID, Name: "auth-pool-as-target",
		SSHCredIDs: []string{sharedAuth.ID}, Script: "hostname",
	})
	if err == nil {
		t.Fatal("expected reject hostless shared SSH as deploy target")
	}

	// legacy single sshCredId still works
	pe, err := st.UpsertProjectEnv(model.ProjectEnvInput{
		ProjectID: p.ID, EnvID: env.ID, Name: "legacy",
		SSHCredID: h1.ID, Script: "echo 1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(pe.SSHCredIDs) != 1 || pe.SSHCredIDs[0] != h1.ID {
		t.Fatalf("legacy migrate=%v", pe.SSHCredIDs)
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
