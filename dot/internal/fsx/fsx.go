package fsx

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/fmind/dot/dot/internal/errs"
)

// ReadDirNamesFD reads entry names from an open directory descriptor without re-opening by path.
func ReadDirNamesFD(dirFD int, label string) ([]string, error) {
	dupFD, err := unix.FcntlInt(uintptr(dirFD), unix.F_DUPFD_CLOEXEC, 0) // #nosec G115 -- valid open fd
	if err != nil {
		return nil, err
	}
	if _, err := unix.Seek(dupFD, 0, io.SeekStart); err != nil {
		_ = unix.Close(dupFD)
		return nil, err
	}
	f := os.NewFile(uintptr(dupFD), label) // #nosec G115 -- valid duped fd
	defer func() { _ = f.Close() }()
	return f.Readdirnames(-1)
}

const dirFlags = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_NONBLOCK | unix.O_CLOEXEC

// ErrOwnership reports a file or directory not owned by the current user.
var ErrOwnership = errors.New("not owned by current user")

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
	if uint64(st.Uid) != uint64(os.Getuid()) { // #nosec G115 -- uid is non-negative
		_ = unix.Close(fd)
		return -1, st, fmt.Errorf("%s: %w", dir, ErrOwnership)
	}
	return fd, st, nil
}

// RejectSymlinkPath fails if path or any ancestor inside home is a symlink.
func RejectSymlinkPath(path, home, label string) error {
	if home != "" {
		if rel, err := filepath.Rel(home, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			cur := home
			if rel != "." {
				for part := range strings.SplitSeq(rel, string(filepath.Separator)) {
					cur = filepath.Join(cur, part)
					if isSymlink(cur) {
						return errs.New(errs.CodePermission, "refusing symlinked "+label+": "+cur)
					}
				}
			}
			return nil
		}
	}
	if isSymlink(path) {
		return errs.New(errs.CodePermission, "refusing symlinked "+label+": "+path)
	}
	return nil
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
		return nil, false, errs.New(errs.CodePermission, "refusing symlinked "+label+": "+path)
	}
	if !info.Mode().IsRegular() {
		return nil, false, errs.New(errs.CodePermission, "refusing non-regular "+label+": "+path)
	}
	return info, true, nil
}

func repairRegular(dirFD int, name string, currentMode os.FileMode, expectedMode uint32) string {
	openMode := unix.O_RDONLY
	if currentMode&0o400 == 0 && currentMode&0o200 != 0 {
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
		return "repair failed"
	}
	defer func() { _ = unix.Close(fd) }()

	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return "repair failed"
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return "not a regular file"
	}
	if uint64(st.Uid) != uint64(os.Getuid()) { // #nosec G115 -- uid is non-negative
		return "not owned by current user"
	}
	if err := unix.Fchmod(fd, expectedMode); err != nil {
		return "repair failed"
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
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOENT) {
			return ""
		}
		return fmt.Sprintf("%s/%s: unable to inspect (%v)", dir, name, err)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG || uint64(st.Uid) != uint64(os.Getuid()) { // #nosec G115 -- uid is non-negative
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
	if uint64(st.Uid) != uint64(os.Getuid()) { // #nosec G115 -- uid is non-negative
		return dir + "/" + name + ": not owned by current user"
	}
	cur := os.FileMode(st.Mode & 0o7777)
	if cur&^0o600 != 0 {
		if errMsg := RepairFileInDir(dirFD, name, cur, 0o600); errMsg != "" {
			return dir + "/" + name + ": " + errMsg
		}
	}
	return ""
}

// WriteAtomicFile replaces path atomically via a synced temp file in the same directory.
func WriteAtomicFile(path string, content []byte, mode os.FileMode) error {
	if isSymlink(path) {
		return errs.New(errs.CodePermission, "refusing to overwrite symlink: "+path)
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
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
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return err
	}
	if dirFD, err := unix.Open(dir, dirFlags, 0); err == nil {
		_ = unix.Fsync(dirFD)
		_ = unix.Close(dirFD)
	}
	return nil
}
