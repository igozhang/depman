package git

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCountWorktreeFilesSkipsGit(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, ".git", "objects"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, ".git", "config"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "a.py"), []byte("print(1)"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "pkg"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "pkg", "b.py"), []byte("x"), 0o644)

	n, samples, err := CountWorktreeFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("n=%d samples=%v", n, samples)
	}
}
