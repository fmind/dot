package fsx

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func writeRootTempAndClose(root *os.Root, tmpName string, content []byte, mode os.FileMode) error {
	tmp, err := root.OpenFile(tmpName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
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
		if err := root.Remove(tmpName); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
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
