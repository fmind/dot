// Package fsx provides symlink-safe file reads, atomic writes, and path helpers.
package fsx

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ErrSymlink reports a rejected symlink leaf or symlinked ancestor directory.
var ErrSymlink = errors.New("symlink rejected")

// ErrNotRegular reports a non-regular filesystem entry where a regular file is required.
var ErrNotRegular = errors.New("not a regular file")

// ErrTooLarge reports a file whose contents exceed the caller's maximum byte limit.
var ErrTooLarge = errors.New("file exceeds size limit")

// ExpandPath expands a leading ~ against home (or the current user's home directory).
func ExpandPath(value, home string) string {
	if value != "~" && !strings.HasPrefix(value, "~/") {
		return value
	}
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil || h == "" {
			return value
		}
		home = h
	}
	if value == "~" {
		return home
	}
	return filepath.Join(home, strings.TrimLeft(value[2:], "/"))
}

// RelWithin returns the slash-native relative path of target under base when target is within base.
func RelWithin(base, target string) (string, bool) {
	if base == "" {
		return "", false
	}
	rel, err := filepath.Rel(base, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	return rel, true
}

// IsWithin reports whether target is equal to or nested inside base.
func IsWithin(base, target string) bool {
	_, ok := RelWithin(base, target)
	return ok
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
