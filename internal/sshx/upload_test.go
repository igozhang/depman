package sshx

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUploadDirValidates(t *testing.T) {
	_, err := UploadDir(Target{Host: "127.0.0.1"}, "", "/tmp/x", 0, UploadDirOptions{})
	if err == nil {
		t.Fatal("expected empty local")
	}
	dir := t.TempDir()
	_, err = UploadDir(Target{Host: "127.0.0.1", Password: "x"}, dir, "/", 0, UploadDirOptions{})
	if err == nil {
		t.Fatal("expected reject root remote")
	}
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hi"), 0o644)
}
