// Package fsx provides symlink-safe file reads, atomic writes, and path lookup helpers.
package fsx

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// ErrOwnership reports a file or directory not owned by the current user.
var ErrOwnership = errors.New("not owned by current user")

// ErrSymlink reports a rejected symlink leaf or symlinked ancestor directory.
var ErrSymlink = errors.New("symlink rejected")

// ErrNotRegular reports a non-regular filesystem entry where a regular file is required.
var ErrNotRegular = errors.New("not a regular file")

// ErrTooLarge reports a file whose contents exceed the caller's maximum byte limit.
var ErrTooLarge = errors.New("file exceeds size limit")

// ErrInvalidUTF8 reports a file whose contents are not valid UTF-8.
var ErrInvalidUTF8 = errors.New("file is not valid UTF-8")

// IsCurrentUID reports whether uid matches the current effective user ID.
func IsCurrentUID(uid uint32) bool {
	return int64(uid) == int64(os.Geteuid())
}

// IsOwnedByCurrentUser reports whether info is owned by the current effective UID.
func IsOwnedByCurrentUser(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && IsCurrentUID(st.Uid)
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

// ResolveHome returns home when non-empty or os.UserHomeDir(), failing closed if unset or empty.
func ResolveHome(home string) (string, error) {
	if home != "" {
		return home, nil
	}
	resolved, err := os.UserHomeDir()
	if err != nil || resolved == "" {
		return "", errors.New("home directory is not set; set HOME before running this command")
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

// IsExecutableRegular reports whether path resolves to an executable regular file.
func IsExecutableRegular(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && unix.Access(path, unix.X_OK) == nil
}

// LookInPath searches pathList for an executable regular file named tool.
func LookInPath(tool, pathList string) (string, bool) {
	for dir := range strings.SplitSeq(pathList, string(os.PathListSeparator)) {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, tool)
		if IsExecutableRegular(cand) {
			return cand, true
		}
	}
	return "", false
}
