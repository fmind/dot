package main

import (
	"errors"
	"os"
	"path/filepath"
)

// findRoot returns the repository root (walking up from cwd until dot/go.mod and mise.toml exist).
func findRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return findRootFrom(cwd)
}

// findRootFrom walks up from dir until mise.toml and dot/go.mod exist, failing closed otherwise.
func findRootFrom(dir string) (string, error) {
	cur := dir
	for {
		if isFile(filepath.Join(cur, "mise.toml")) && isFile(filepath.Join(cur, "dot", "go.mod")) {
			return cur, nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", errors.New("could not locate repository root (missing mise.toml and dot/go.mod)")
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
