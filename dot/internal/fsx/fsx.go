// Package fsx provides symlink-safe file reads, atomic writes, and path lookup helpers.
package fsx

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// ReadDirNamesFD reads entry names from an open directory descriptor without re-opening by path.
func ReadDirNamesFD(dirFD int, label string) ([]string, error) {
	dupFD, err := unix.FcntlInt(uintptr(dirFD), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	if _, err := unix.Seek(dupFD, 0, io.SeekStart); err != nil {
		_ = unix.Close(dupFD)
		return nil, err
	}
	f := os.NewFile(uintptr(dupFD), label)
	defer func() { _ = f.Close() }()
	return f.Readdirnames(-1)
}

const dirFlags = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_NONBLOCK | unix.O_CLOEXEC

// IsCurrentUID reports whether uid matches the current effective user ID.
func IsCurrentUID(uid uint32) bool {
	return int64(uid) == int64(os.Geteuid())
}

// ErrOwnership reports a file or directory not owned by the current user.
var ErrOwnership = errors.New("not owned by current user")

// ErrSymlink reports a rejected symlink leaf or symlinked ancestor directory.
var ErrSymlink = errors.New("symlink rejected")

// ErrNotRegular reports a non-regular filesystem entry where a regular file is required.
var ErrNotRegular = errors.New("not a regular file")

// OpenOwnedDir opens an existing directory owned by the current user without following symlinks.
func OpenOwnedDir(dir string) (int, unix.Stat_t, error) {
	var st unix.Stat_t
	fd, err := unix.Open(dir, dirFlags, 0)
	if err != nil {
		return -1, st, err
	}
	if err := unix.Fstat(fd, &st); err != nil {
		_ = unix.Close(fd)
		return -1, st, err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR {
		_ = unix.Close(fd)
		return -1, st, syscall.ENOTDIR
	}
	if !IsCurrentUID(st.Uid) {
		_ = unix.Close(fd)
		return -1, st, fmt.Errorf("%s: %w", dir, ErrOwnership)
	}
	return fd, st, nil
}

// RejectSymlinkPath fails if path or any ancestor inside home is a symlink.
func RejectSymlinkPath(path, home, label string) error {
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

// LstatRegular returns lstat metadata for a regular file, (nil, false, nil) if absent, or an error for symlinks/special files.
func LstatRegular(path, label string) (os.FileInfo, bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, false, fmt.Errorf("refusing symlinked %s: %s (%w)", label, path, ErrSymlink)
	}
	if !info.Mode().IsRegular() {
		return nil, false, fmt.Errorf("refusing non-regular %s: %s (%w)", label, path, ErrNotRegular)
	}
	return info, true, nil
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

func writeRootTempAndClose(root *os.Root, tmpName string, content []byte, mode os.FileMode) error {
	tmp, err := root.OpenFile(tmpName, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, mode)
	if err != nil {
		return err
	}
	cleanup := func() {
		_ = root.Remove(tmpName)
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	return nil
}

func randomTempName(dir, base string) (string, error) {
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	name := "." + base + "." + hex.EncodeToString(nonce[:]) + ".tmp"
	if dir != "." && dir != "" {
		return filepath.Join(dir, name), nil
	}
	return name, nil
}

// WriteRootAtomic replaces rel inside root atomically via a random-nonce synced temp file.
// Parent directories are created as needed and existing leaf symlinks are refused.
func WriteRootAtomic(root *os.Root, rel string, content []byte, mode os.FileMode) error {
	parent := filepath.Dir(rel)
	base := filepath.Base(rel)
	if parent != "." && parent != "" {
		if err := root.MkdirAll(parent, 0o755); err != nil {
			return err
		}
	}
	if info, lerr := root.Lstat(rel); lerr == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to overwrite symlink: %s (%w)", rel, ErrSymlink)
	}
	tmpRel, err := randomTempName(parent, base)
	if err != nil {
		return err
	}
	if err := writeRootTempAndClose(root, tmpRel, content, mode); err != nil {
		return err
	}
	if err := root.Rename(tmpRel, rel); err != nil {
		_ = root.Remove(tmpRel)
		return err
	}
	syncDir := "."
	if parent != "" {
		syncDir = parent
	}
	if d, derr := root.Open(syncDir); derr == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

func writeAtomicInDir(path string, content []byte, mode os.FileMode, exclusive bool) error {
	dir := filepath.Dir(path)
	base := filepath.Base(path)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if info, lerr := root.Lstat(base); lerr == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to overwrite symlink: %s (%w)", path, ErrSymlink)
	} else if exclusive && lerr == nil {
		return os.ErrExist
	}
	tmpName, err := randomTempName(".", base)
	if err != nil {
		return err
	}
	if err := writeRootTempAndClose(root, tmpName, content, mode); err != nil {
		return err
	}
	cleanup := func() {
		_ = root.Remove(tmpName)
	}
	if exclusive {
		if err := root.Link(tmpName, base); err != nil {
			cleanup()
			return err
		}
		cleanup()
	} else if err := root.Rename(tmpName, base); err != nil {
		cleanup()
		return err
	}
	if d, derr := root.Open("."); derr == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

// WriteAtomicFile replaces path atomically via a synced temp file inside an os.Root handle.
func WriteAtomicFile(path string, content []byte, mode os.FileMode) error {
	return writeAtomicInDir(path, content, mode, false)
}

// WriteAtomicFileExclusive creates path atomically without overwriting an existing entry.
// Returns os.ErrExist if path already exists.
func WriteAtomicFileExclusive(path string, content []byte, mode os.FileMode) error {
	return writeAtomicInDir(path, content, mode, true)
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

// IsOwnedByCurrentUser reports whether info is owned by the current effective UID.
func IsOwnedByCurrentUser(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && IsCurrentUID(st.Uid)
}

// ReadRootFile reads rel confined inside baseDir via os.OpenRoot, blocking traversal and symlink escapes.
func ReadRootFile(baseDir, rel string) ([]byte, error) {
	root, err := os.OpenRoot(baseDir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return root.ReadFile(rel)
}

// ReadRootFileBounded opens rel inside root without following symlinks or blocking on FIFOs,
// verifies it is a regular file, and reads at most maxBytes bytes (returning an error if larger).
func ReadRootFileBounded(root *os.Root, rel string, maxBytes int64) ([]byte, error) {
	if info, lerr := root.Lstat(rel); lerr != nil {
		return nil, lerr
	} else if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("refusing symlinked file: %s (%w)", rel, ErrSymlink)
	}
	f, err := root.OpenFile(rel, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, unix.ELOOP) {
			return nil, fmt.Errorf("refusing symlinked file: %s (%w)", rel, ErrSymlink)
		}
		return nil, err
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file: %s (%w)", rel, ErrNotRegular)
	}
	limit := maxBytes
	if maxBytes >= 0 && maxBytes < math.MaxInt64 {
		limit = maxBytes + 1
	}
	data, err := io.ReadAll(io.LimitReader(f, limit))
	if err != nil {
		return nil, err
	}
	if maxBytes >= 0 && int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%s exceeds %d byte limit", rel, maxBytes)
	}
	return data, nil
}

// LookInPath searches pathList for an executable regular file named tool.
func LookInPath(tool, pathList string) (string, bool) {
	for dir := range strings.SplitSeq(pathList, string(os.PathListSeparator)) {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, tool)
		if info, err := os.Stat(cand); err == nil && info.Mode().IsRegular() && unix.Access(cand, unix.X_OK) == nil {
			return cand, true
		}
	}
	return "", false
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

func rejectSymlinkAncestors(raw, label string) (string, error) {
	candidate := raw
	if !filepath.IsAbs(candidate) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("resolve working directory: %w", err)
		}
		candidate = filepath.Join(cwd, candidate)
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

// OpenRegularNoFollow opens path without following a leaf symlink or blocking on FIFOs,
// verifying via fstat that the opened descriptor refers to a regular file.
func OpenRegularNoFollow(path, label string) (*os.File, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, unix.ELOOP) {
			return nil, fmt.Errorf("refusing symlinked %s: %s (%w)", label, path, ErrSymlink)
		}
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		_ = f.Close()
		return nil, fmt.Errorf("%s must be a regular file: %s (%w)", label, path, ErrNotRegular)
	}
	return f, nil
}

// ReadRegularFollowingSafe opens path without blocking on FIFOs (following symlinks when present),
// verifies via fstat that the opened descriptor is a regular file, and reads up to maxBytes+1 bytes.
func ReadRegularFollowingSafe(path, label string, maxBytes int64) ([]byte, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s must be a regular file: %s (%w)", label, path, ErrNotRegular)
	}
	limit := maxBytes
	if maxBytes >= 0 && maxBytes < math.MaxInt64 {
		limit = maxBytes + 1
	}
	return io.ReadAll(io.LimitReader(f, limit))
}

// ReadRegularSafe rejects symlink chains, opens path with O_NOFOLLOW|O_NONBLOCK, checks regular file mode,
// and reads up to maxBytes+1 bytes so callers can detect oversized inputs explicitly.
func ReadRegularSafe(path, label string, maxBytes int64) ([]byte, error) {
	resolved, err := RejectSymlinkChain(path, label)
	if err != nil {
		return nil, err
	}
	f, err := OpenRegularNoFollow(resolved, label)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	limit := maxBytes
	if maxBytes >= 0 && maxBytes < math.MaxInt64 {
		limit = maxBytes + 1
	}
	return io.ReadAll(io.LimitReader(f, limit))
}

// RejectSymlinkOutputPath validates a target output file path against symlink chains, existing directories, and forbidden inputs.
func RejectSymlinkOutputPath(raw string, forbidden map[string]struct{}) (string, error) {
	candidate, err := rejectSymlinkAncestors(raw, "output path")
	if err != nil {
		return "", err
	}
	parentResolved := EvalRealAncestor(filepath.Dir(candidate))
	resolved := filepath.Join(parentResolved, filepath.Base(candidate))
	if info, statErr := os.Lstat(resolved); statErr == nil && info.IsDir() {
		return "", errors.New("output path must not be an existing directory: " + raw)
	}
	if _, hit := forbidden[resolved]; hit {
		return "", errors.New("output path must differ from input files: " + raw)
	}
	return resolved, nil
}
