package deploy

import (
	"fmt"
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

func TestBuildRemotePrepareScript(t *testing.T) {
	got := buildRemotePrepareScript("igo", "/data/1202igo")
	if !strings.Contains(got, "sudo -n mkdir -p -- '/data/1202igo'") {
		t.Fatalf("mkdir: %q", got)
	}
	if !strings.Contains(got, "sudo -n chown -R -- 'igo' '/data/1202igo'") {
		t.Fatalf("temp chown: %q", got)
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

func TestFormatUploadErr(t *testing.T) {
	got := formatUploadErr("igo", "172.27.244.236", "/data/1202igo", fmt.Errorf("创建远端目录失败 /data/1202igo: permission denied"))
	if !strings.Contains(got, "igo@172.27.244.236 → /data/1202igo") {
		t.Fatalf("target: %q", got)
	}
	if !strings.Contains(got, "写权限") {
		t.Fatalf("want permission hint: %q", got)
	}
}
