package tasks

import (
	"os"
	"path/filepath"
)

// FindRoot returns the repository root (walking up from cwd until dot/go.mod and mise.toml exist).
func FindRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	cur := cwd
	for {
		if isFile(filepath.Join(cur, "mise.toml")) && isFile(filepath.Join(cur, "dot", "go.mod")) {
			return cur, nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return cwd, nil
		}
		cur = parent
	}
}

func isFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func isSymlink(p string) bool {
	info, err := os.Lstat(p)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}
