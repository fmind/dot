package fsx

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

const dirFlags = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_NONBLOCK | unix.O_CLOEXEC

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

// ReadRootFile reads rel confined inside baseDir via os.OpenRoot, blocking traversal and symlink escapes.
func ReadRootFile(baseDir, rel string) ([]byte, error) {
	root, err := os.OpenRoot(baseDir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return root.ReadFile(rel)
}

func readBounded(f *os.File, label string, maxBytes int64) ([]byte, error) {
	if maxBytes < 0 {
		return nil, fmt.Errorf("%s: negative byte limit %d", label, maxBytes)
	}
	limit := maxBytes
	if maxBytes < math.MaxInt64 {
		limit = maxBytes + 1
	}
	data, err := io.ReadAll(io.LimitReader(f, limit))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%s exceeds %d byte limit (%w)", label, maxBytes, ErrTooLarge)
	}
	return data, nil
}

func lstatRootNoSymlinks(root *os.Root, rel string) (os.FileInfo, error) {
	if rel == "" || filepath.IsAbs(rel) {
		return nil, fmt.Errorf("invalid root-relative path: %s", rel)
	}
	slash := filepath.ToSlash(rel)
	var cur string
	var leafInfo os.FileInfo
	for part := range strings.SplitSeq(slash, "/") {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			return nil, fmt.Errorf("refusing parent traversal in path: %s (%w)", rel, os.ErrInvalid)
		}
		if cur == "" {
			cur = part
		} else {
			cur += "/" + part
		}
		info, err := root.Lstat(filepath.FromSlash(cur))
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("refusing symlinked path: %s (%w)", cur, ErrSymlink)
		}
		leafInfo = info
	}
	if leafInfo == nil {
		return root.Lstat(".")
	}
	return leafInfo, nil
}

// ReadRootFileBounded opens rel inside root without following intermediate or leaf symlinks or blocking on FIFOs,
// verifies it is a regular file matching the pre-open lstat identity, and reads at most maxBytes bytes.
func ReadRootFileBounded(root *os.Root, rel string, maxBytes int64) ([]byte, error) {
	leafInfo, err := lstatRootNoSymlinks(root, rel)
	if err != nil {
		return nil, err
	}
	f, err := root.OpenFile(rel, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(leafInfo, fi) {
		return nil, fmt.Errorf("file replaced during open: %s (%w)", rel, ErrSymlink)
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file: %s (%w)", rel, ErrNotRegular)
	}
	return readBounded(f, rel, maxBytes)
}

// ReadRootUTF8Bounded reads rel inside root with bounded size and validates UTF-8 encoding.
func ReadRootUTF8Bounded(root *os.Root, rel string, maxBytes int64) ([]byte, error) {
	data, err := ReadRootFileBounded(root, rel, maxBytes)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("%s: %w", rel, ErrInvalidUTF8)
	}
	return data, nil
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
// verifies via fstat that the opened descriptor is a regular file, and returns ErrTooLarge if it exceeds maxBytes.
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
	return readBounded(f, label, maxBytes)
}

// ReadRegularSafe rejects symlink chains, opens path with O_NOFOLLOW|O_NONBLOCK, checks regular file mode,
// and returns ErrTooLarge if the file exceeds maxBytes.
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
	return readBounded(f, label, maxBytes)
}
