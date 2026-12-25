package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fmind/dot/dot/internal/runner"
)

const (
	taskMaxDiagLines = 40
	taskMaxDiagBytes = 4000
)

func combineTaskOutput(res runner.CommandResult) string {
	se := strings.TrimSpace(res.Stderr)
	so := strings.TrimSpace(res.Stdout)
	switch {
	case se != "" && so != "":
		return se + "\n" + so
	case se != "":
		return se
	default:
		return so
	}
}

func formatTaskFailure(label string, res runner.CommandResult) error {
	detail := runner.DiagnosticBlock(combineTaskOutput(res), taskMaxDiagLines, taskMaxDiagBytes)
	if detail == "" {
		return fmt.Errorf("%s failed (%d)", label, res.ReturnCode)
	}
	return fmt.Errorf("%s failed (%d):\n%s", label, res.ReturnCode, detail)
}

func runCheckedTask(ctx context.Context, r runner.Runner, args []string, opts runner.RunOptions, label string) (runner.CommandResult, error) {
	opts.Check = false
	res, err := r.Run(ctx, args, opts)
	if err != nil {
		return res, fmt.Errorf("%s failed: %w", label, err)
	}
	if res.ReturnCode != 0 {
		return res, formatTaskFailure(label, res)
	}
	return res, nil
}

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
