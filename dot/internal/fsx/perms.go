package fsx

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// RejectSymlinkPath fails if path or any ancestor inside home is a symlink.
func RejectSymlinkPath(path, home, label string) error {
	if err := checkRawSymlinkTraversal(path, label); err != nil {
		return err
	}
	base, rel, ok := resolveWithinHome(home, path)
	if !ok {
		if isSymlink(path) {
			return fmt.Errorf("refusing symlinked %s: %s (%w)", label, path, ErrSymlink)
		}
		return nil
	}
	if rel == "." {
		return nil
	}
	cur := base
	for part := range strings.SplitSeq(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		if isSymlink(cur) {
			return fmt.Errorf("refusing symlinked %s: %s (%w)", label, cur, ErrSymlink)
		}
	}
	return nil
}

func resolveWithinHome(home, path string) (base, rel string, ok bool) {
	if home == "" {
		return "", "", false
	}
	cleanHome := filepath.Clean(home)
	cleanPath := filepath.Clean(path)
	if r, in := RelWithin(cleanHome, cleanPath); in {
		return cleanHome, r, true
	}
	if resolved, err := filepath.EvalSymlinks(cleanHome); err == nil {
		if r, in := RelWithin(resolved, cleanPath); in {
			return resolved, r, true
		}
	}
	homeInfo, err := os.Stat(cleanHome)
	if err != nil {
		return "", "", false
	}
	// Walk upward keeping the shallowest SameFile ancestor so an inner symlink cycle
	// pointing back to home cannot hide itself behind a deeper match.
	matched := ""
	for cur := cleanPath; ; {
		if curInfo, serr := os.Stat(cur); serr == nil && os.SameFile(homeInfo, curInfo) {
			matched = cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	if matched != "" {
		if r, in := RelWithin(matched, cleanPath); in {
			return matched, r, true
		}
	}
	return "", "", false
}

func isSymlink(p string) bool {
	info, err := os.Lstat(p)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

func isMacOSSystemSymlink(p string) bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	if !isSymlink(p) {
		return false
	}
	resolved, err := filepath.EvalSymlinks(p)
	return err == nil && resolved == "/private"+p
}

func hasDotDotSegment(slash string) bool {
	for part := range strings.SplitSeq(slash, "/") {
		if part == ".." {
			return true
		}
	}
	return false
}

func checkRawSymlinkTraversal(raw, label string) error {
	slash := filepath.ToSlash(raw)
	if !hasDotDotSegment(slash) {
		return nil
	}
	cur := ""
	if strings.HasPrefix(slash, "/") {
		cur = "/"
	} else {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("resolve working directory: %w", err)
		}
		cur = filepath.Clean(cwd)
	}
	for part := range strings.SplitSeq(slash, "/") {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			if cur != "" && cur != "/" && isSymlink(cur) && !isMacOSSystemSymlink(cur) {
				return fmt.Errorf("refusing symlinked %s: %s (%w)", label, cur, ErrSymlink)
			}
			cur = filepath.Dir(cur)
			continue
		}
		cur = filepath.Join(cur, part)
		if isSymlink(cur) && !isMacOSSystemSymlink(cur) {
			return fmt.Errorf("refusing symlinked %s: %s (%w)", label, cur, ErrSymlink)
		}
	}
	return nil
}

func rejectSymlinkAncestors(raw, label string) (string, error) {
	candidate := raw
	if !filepath.IsAbs(candidate) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("resolve working directory: %w", err)
		}
		candidate = cwd + string(filepath.Separator) + candidate
	}
	if err := checkRawSymlinkTraversal(candidate, label); err != nil {
		return "", err
	}
	candidate = filepath.Clean(candidate)
	if isSymlink(candidate) {
		return "", fmt.Errorf("refusing symlinked %s: %s (%w)", label, raw, ErrSymlink)
	}
	for cur := filepath.Dir(candidate); ; cur = filepath.Dir(cur) {
		if isSymlink(cur) && !isMacOSSystemSymlink(cur) {
			return "", fmt.Errorf("refusing %s under symlinked directory: %s (%w)", label, raw, ErrSymlink)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
	}
	return candidate, nil
}

// RejectSymlinkChain rejects path or any ancestor symlink (except macOS system symlinks) and returns its resolved path.
func RejectSymlinkChain(path, label string) (string, error) {
	candidate, err := rejectSymlinkAncestors(path, label)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", err
	}
	return resolved, nil
}

// RejectSymlinkOutputPath validates a target output file path against symlink chains and existing directories.
func RejectSymlinkOutputPath(raw string) (string, error) {
	candidate, err := rejectSymlinkAncestors(raw, "output path")
	if err != nil {
		return "", err
	}
	parentResolved := EvalRealAncestor(filepath.Dir(candidate))
	resolved := filepath.Join(parentResolved, filepath.Base(candidate))
	if info, statErr := os.Lstat(resolved); statErr == nil && info.IsDir() {
		return "", errors.New("output path must not be an existing directory: " + raw)
	}
	return resolved, nil
}

func repairModeLessFile(dirFD int, name string, expectedMode uint32) string {
	var st unix.Stat_t
	var err error
	if dirFD >= 0 {
		err = unix.Fstatat(dirFD, name, &st, unix.AT_SYMLINK_NOFOLLOW)
	} else {
		err = unix.Lstat(name, &st)
	}
	if err != nil {
		return "repair failed: " + err.Error()
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return "not a regular file"
	}
	if !IsCurrentUID(st.Uid) {
		return "not owned by current user"
	}
	if dirFD >= 0 {
		err = unix.Fchmodat(dirFD, name, expectedMode, 0)
	} else {
		err = os.Chmod(name, os.FileMode(expectedMode))
	}
	if err != nil {
		return "repair failed: " + err.Error()
	}
	return ""
}

func repairRegular(dirFD int, name string, currentMode os.FileMode, expectedMode uint32) string {
	if currentMode&0o600 == 0 {
		return repairModeLessFile(dirFD, name, expectedMode)
	}
	openMode := unix.O_RDONLY
	if currentMode&0o400 == 0 {
		openMode = unix.O_WRONLY
	}
	var fd int
	var err error
	if dirFD >= 0 {
		fd, err = unix.Openat(dirFD, name, openMode|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	} else {
		fd, err = unix.Open(name, openMode|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	}
	if err != nil {
		return "repair failed: " + err.Error()
	}
	defer func() { _ = unix.Close(fd) }()

	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return "repair failed: " + err.Error()
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return "not a regular file"
	}
	if !IsCurrentUID(st.Uid) {
		return "not owned by current user"
	}
	if err := unix.Fchmod(fd, expectedMode); err != nil {
		return "repair failed: " + err.Error()
	}
	return ""
}

// RepairRegularFile repairs permissions on a regular user-owned file without following symlinks.
func RepairRegularFile(path string, currentMode, expectedMode os.FileMode) string {
	return repairRegular(-1, path, currentMode, uint32(expectedMode.Perm()))
}

// RepairFileInDir repairs permissions on one regular user-owned file pinned to dirFD.
func RepairFileInDir(dirFD int, name string, currentMode, expectedMode os.FileMode) string {
	return repairRegular(dirFD, name, currentMode, uint32(expectedMode.Perm()))
}

// TightenPrivateDir enforces 0700 on dir and 0600 on its regular files using one pinned dirfd.
func TightenPrivateDir(dir string, unlinkNames []string) []string {
	dirFD, st, err := OpenOwnedDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if errors.Is(err, syscall.ENOTDIR) {
			return []string{dir + ": not a directory"}
		}
		if errors.Is(err, ErrOwnership) {
			return []string{err.Error()}
		}
		return []string{fmt.Sprintf("%s: unable to open safely (%v)", dir, err)}
	}
	defer func() { _ = unix.Close(dirFD) }()

	var issues []string
	if st.Mode&0o7777&^0o700 != 0 {
		if err := unix.Fchmod(dirFD, 0o700); err != nil {
			issues = append(issues, fmt.Sprintf("%s: failed to chmod 0700 (%v)", dir, err))
		}
	}
	for _, name := range unlinkNames {
		if issue := unlinkRegularInDir(dirFD, dir, name); issue != "" {
			issues = append(issues, issue)
		}
	}
	names, err := ReadDirNamesFD(dirFD, dir)
	if err != nil {
		return append(issues, fmt.Sprintf("%s: unable to list (%v)", dir, err))
	}
	slices.Sort(names)
	for _, name := range names {
		if issue := tightenEntryInDir(dirFD, dir, name); issue != "" {
			issues = append(issues, issue)
		}
	}
	return issues
}

func unlinkRegularInDir(dirFD int, dir, name string) string {
	var st unix.Stat_t
	if err := unix.Fstatat(dirFD, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ""
		}
		return fmt.Sprintf("%s/%s: unable to inspect (%v)", dir, name, err)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG || !IsCurrentUID(st.Uid) {
		return dir + "/" + name + ": refused to remove non-regular or foreign file"
	}
	if err := unix.Unlinkat(dirFD, name, 0); err != nil && !errors.Is(err, syscall.ENOENT) {
		return fmt.Sprintf("%s/%s: failed to remove (%v)", dir, name, err)
	}
	return ""
}

func tightenEntryInDir(dirFD int, dir, name string) string {
	var st unix.Stat_t
	if err := unix.Fstatat(dirFD, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		if errors.Is(err, syscall.ENOENT) {
			return ""
		}
		return fmt.Sprintf("%s/%s: unable to inspect (%v)", dir, name, err)
	}
	kind := st.Mode & unix.S_IFMT
	if kind == unix.S_IFDIR {
		return ""
	}
	if kind != unix.S_IFREG {
		return dir + "/" + name + ": skipped non-regular entry"
	}
	if !IsCurrentUID(st.Uid) {
		return dir + "/" + name + ": not owned by current user"
	}
	cur := uint64(st.Mode & 0o7777)
	if cur&^0o600 != 0 {
		if errMsg := RepairFileInDir(dirFD, name, os.FileMode(cur&0o777), 0o600); errMsg != "" {
			return dir + "/" + name + ": " + errMsg
		}
	}
	return ""
}
