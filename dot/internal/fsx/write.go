package fsx

import (
	"crypto/rand"
	"encoding/hex"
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

func randomTempName(base string) (string, error) {
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	return "." + base + "." + hex.EncodeToString(nonce[:]) + ".tmp", nil
}

// WriteAtomicFile replaces path atomically via a synced temp file inside an os.Root handle.
func WriteAtomicFile(path string, content []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	base := filepath.Base(path)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if info, lerr := root.Lstat(base); lerr == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to overwrite symlink: %s (%w)", path, ErrSymlink)
	}
	tmpName, err := randomTempName(base)
	if err != nil {
		return err
	}
	if err := writeRootTempAndClose(root, tmpName, content, mode); err != nil {
		return err
	}
	if err := root.Rename(tmpName, base); err != nil {
		_ = root.Remove(tmpName)
		return err
	}
	if d, derr := root.Open("."); derr == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}
