package deploy

import (
	"strings"
	"testing"
	"time"
)

func TestDefaultRemotePath(t *testing.T) {
	got := defaultRemotePath(time.Date(2026, 11, 30, 10, 7, 0, 0, time.Local))
	if got != "/tmp/depman-202611301007" {
		t.Fatalf("got %s", got)
	}
}

func TestWrapScriptWithGitdir(t *testing.T) {
	got := wrapScriptWithGitdir("/tmp/pys", "ls \"$gitdir\"")
	if !strings.HasPrefix(got, "export gitdir='/tmp/pys'\n") {
		t.Fatalf("prefix: %q", got)
	}
	if !strings.Contains(got, `ls "$gitdir"`) {
		t.Fatalf("script body missing: %q", got)
	}
	quoted := wrapScriptWithGitdir(`/tmp/o'neal`, "true")
	if !strings.Contains(quoted, `'/tmp/o'\''neal'`) {
		t.Fatalf("quote escape: %q", quoted)
	}
}

func TestBuildRemoteChownScript(t *testing.T) {
	got := buildRemoteChownScript("www-data:www-data", "/tmp/pys")
	if !strings.Contains(got, "chown -R -- 'www-data:www-data' '/tmp/pys'") {
		t.Fatalf("chown: %q", got)
	}
	if !strings.Contains(got, "sudo -n chown") {
		t.Fatalf("want non-interactive sudo: %q", got)
	}
	if !strings.Contains(got, `id -u`) {
		t.Fatalf("want root check: %q", got)
	}
}
