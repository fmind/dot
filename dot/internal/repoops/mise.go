package repoops

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/fmind/dot/dot/internal/fsx"
)

// CopyRegularDir copies a regular directory tree via os.Root, rejecting symlinks.
func CopyRegularDir(src, dst string) error {
	srcRoot, err := os.OpenRoot(src)
	if err != nil {
		return err
	}
	defer func() { _ = srcRoot.Close() }()
	return fs.WalkDir(srcRoot.FS(), ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("refusing symlink in sidecar dir: %s", filepath.Join(src, p))
		}
		target := filepath.Join(dst, filepath.FromSlash(p))
		if d.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		data, err := srcRoot.ReadFile(filepath.FromSlash(p))
		if err != nil {
			return err
		}
		return fsx.WriteAtomicFile(target, data, info.Mode().Perm())
	})
}

// StageGlobalMise copies dot_config/mise config, lockfile, and exact_locks sidecars into ws/.config/mise.
func StageGlobalMise(root, ws string) (string, error) {
	source := filepath.Join(fsx.EvalReal(root), "dot_config", "mise")
	cfg := filepath.Join(ws, ".config", "mise")
	if err := os.MkdirAll(cfg, 0o750); err != nil {
		return "", err
	}
	for _, name := range []string{"config.toml", "mise.lock"} {
		data, err := fsx.ReadRootFile(source, name)
		if err != nil {
			return "", fmt.Errorf("read %s: %w", name, err)
		}
		if err := fsx.WriteAtomicFile(filepath.Join(cfg, name), data, 0o600); err != nil {
			return "", err
		}
	}
	exactLocks := filepath.Join(source, "exact_locks")
	if info, statErr := os.Stat(exactLocks); statErr == nil && info.IsDir() {
		if err := CopyRegularDir(exactLocks, filepath.Join(cfg, "locks")); err != nil {
			return "", err
		}
	}
	return cfg, nil
}

// IsolatedGlobalMiseEnv returns mise environment variables scoped to an isolated staged global config.
func IsolatedGlobalMiseEnv(ws, cfg, physRoot, locked string) map[string]string {
	trusted := ws
	if physRoot != "" {
		trusted = ws + string(os.PathListSeparator) + physRoot
	}
	return map[string]string{
		"MISE_CONFIG_DIR":           cfg,
		"MISE_GLOBAL_CONFIG_FILE":   filepath.Join(cfg, "config.toml"),
		"MISE_LOCKED":               locked,
		"MISE_STATE_DIR":            filepath.Join(ws, "state-mise"),
		"MISE_SYSTEM_CONFIG_DIR":    filepath.Join(ws, "system-mise"),
		"MISE_SYSTEM_CONFIG_FILE":   filepath.Join(ws, "system-mise", "config.toml"),
		"MISE_TRUSTED_CONFIG_PATHS": trusted,
	}
}
