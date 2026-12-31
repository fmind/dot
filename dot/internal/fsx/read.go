package fsx

import (
	"fmt"
	"io"
	"math"
	"os"
	"syscall"
)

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

// ReadRegularFollowingSafe opens path without blocking on FIFOs (following symlinks when present),
// verifies via fstat that the opened descriptor is a regular file, and returns ErrTooLarge if it exceeds maxBytes.
func ReadRegularFollowingSafe(path, label string, maxBytes int64) ([]byte, error) {
	//nolint:gosec // G304: central bounded regular-file reader.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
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
