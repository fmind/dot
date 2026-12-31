// Package repoops provides shared repository-maintenance helpers for dot-ops and offline contract tests.
package repoops

import (
	"errors"
	"os"
	"path/filepath"
)

func isRegularFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

// FindRepoRoot walks upward from the current working directory to locate the fmind/dot repository root.
func FindRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if isRegularFile(filepath.Join(dir, "mise.toml")) && isRegularFile(filepath.Join(dir, "dot", "go.mod")) {
			if resolved, rerr := filepath.EvalSymlinks(dir); rerr == nil {
				return resolved, nil
			}
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("could not locate fmind/dot repository root (mise.toml + dot/go.mod)")
		}
		dir = parent
	}
}
