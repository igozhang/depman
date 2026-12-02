package sshx

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/pkg/sftp"
)

// UploadDirOptions controls directory upload behavior.
type UploadDirOptions struct {
	// SkipGit omits ".git" directories (and their contents) from the upload.
	SkipGit bool
}

// UploadDir recursively uploads localDir to remoteDir over SFTP.
// remoteDir is created if missing. Existing remote files with the same relative
// path are overwritten.
func UploadDir(t Target, localDir, remoteDir string, timeout time.Duration, opts UploadDirOptions) (int, error) {
	localDir = filepath.Clean(strings.TrimSpace(localDir))
	remoteDir = path.Clean(strings.ReplaceAll(strings.TrimSpace(remoteDir), "\\", "/"))
	if localDir == "" || localDir == "." {
		return 0, fmt.Errorf("local dir empty")
	}
	if remoteDir == "" || remoteDir == "." || remoteDir == "/" {
		return 0, fmt.Errorf("remote dir empty or root")
	}
	st, err := os.Stat(localDir)
	if err != nil {
		return 0, err
	}
	if !st.IsDir() {
		return 0, fmt.Errorf("local path is not a directory")
	}
	if timeout <= 0 {
		timeout = 15 * time.Minute
	}

	cli, err := dial(t, 15*time.Second)
	if err != nil {
		return 0, fmt.Errorf("ssh dial: %w", err)
	}
	defer cli.Close()

	sc, err := sftp.NewClient(cli)
	if err != nil {
		return 0, fmt.Errorf("sftp 子系统不可用或握手失败: %w", err)
	}
	defer sc.Close()

	type result struct {
		n   int
		err error
	}
	done := make(chan result, 1)
	go func() {
		n, err := uploadTree(sc, localDir, remoteDir, opts)
		done <- result{n: n, err: err}
	}()
	select {
	case r := <-done:
		return r.n, r.err
	case <-time.After(timeout):
		_ = sc.Close()
		_ = cli.Close()
		return 0, fmt.Errorf("upload timeout after %s", timeout)
	}
}

func uploadTree(sc *sftp.Client, localDir, remoteDir string, opts UploadDirOptions) (int, error) {
	if err := mkdirAll(sc, remoteDir); err != nil {
		return 0, err
	}
	var files int
	err := filepath.Walk(localDir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(localDir, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		for _, part := range parts {
			if opts.SkipGit && part == ".git" {
				if info.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}
		remote := path.Join(remoteDir, filepath.ToSlash(rel))
		if info.IsDir() {
			return mkdirAll(sc, remote)
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		if err := uploadFile(sc, p, remote, info.Mode()); err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		files++
		return nil
	})
	return files, err
}

func mkdirAll(sc *sftp.Client, dir string) error {
	dir = path.Clean(dir)
	if dir == "" || dir == "." || dir == "/" {
		return nil
	}
	var cur string
	if strings.HasPrefix(dir, "/") {
		cur = "/"
	}
	for _, part := range strings.Split(dir, "/") {
		if part == "" {
			continue
		}
		if cur == "/" {
			cur = "/" + part
		} else if cur == "" {
			cur = part
		} else {
			cur = path.Join(cur, part)
		}
		if st, err := sc.Stat(cur); err == nil {
			if st.IsDir() {
				continue
			}
			return fmt.Errorf("remote path exists and is not a directory: %s", cur)
		}
		if err := sc.Mkdir(cur); err != nil {
			// Concurrent create or server-specific "exists" errors: re-stat.
			if st, stErr := sc.Stat(cur); stErr == nil && st.IsDir() {
				continue
			}
			return fmt.Errorf("创建远端目录失败 %s: %w", cur, err)
		}
	}
	return nil
}

func uploadFile(sc *sftp.Client, localPath, remotePath string, mode os.FileMode) error {
	if err := mkdirAll(sc, path.Dir(remotePath)); err != nil {
		return err
	}
	src, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := sc.OpenFile(remotePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return fmt.Errorf("打开远端文件失败 %s: %w", remotePath, err)
	}
	defer dst.Close()
	if _, err := io.Copy(dst, src); err != nil {
		return err
	}
	_ = dst.Chmod(mode.Perm())
	return nil
}
