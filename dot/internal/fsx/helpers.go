package fsx

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/errs"
)

// ResolveHome returns home when non-empty or os.UserHomeDir(), failing closed if unset or empty.
func ResolveHome(home string) (string, error) {
	if home != "" {
		return home, nil
	}
	resolved, err := os.UserHomeDir()
	if err != nil || resolved == "" {
		return "", errs.New(errs.CodeConfig, "home directory is not set; set HOME before running this command")
	}
	return resolved, nil
}

// EvalReal resolves p to an absolute symlink-resolved path, falling back to Abs on errors.
func EvalReal(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		return r
	}
	return abs
}

// EvalRealAncestor resolves symlinks along the longest existing ancestor prefix of p.
func EvalRealAncestor(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		return r
	}
	var tail []string
	cur := abs
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			for _, part := range slices.Backward(tail) {
				r = filepath.Join(r, part)
			}
			return r
		}
	}
}

// ParseMiseBinPaths joins absolute directories from `mise bin-paths` using OS path list separator.
func ParseMiseBinPaths(stdout string) string {
	var dirs []string
	for line := range strings.SplitSeq(stdout, "\n") {
		d := strings.TrimSpace(line)
		if d == "" {
			continue
		}
		if !filepath.IsAbs(d) {
			return ""
		}
		dirs = append(dirs, d)
	}
	return strings.Join(dirs, string(os.PathListSeparator))
}

// LookInPath searches pathList for an executable regular file named tool.
func LookInPath(tool, pathList string) (string, bool) {
	for dir := range strings.SplitSeq(pathList, string(os.PathListSeparator)) {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, tool)
		if info, err := os.Stat(cand); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return cand, true
		}
	}
	return "", false
}
