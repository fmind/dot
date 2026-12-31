package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/repoops"
	"github.com/fmind/dot/dot/internal/runner"
)

type sidecarReport struct {
	Root     string `json:"root"`
	Sidecars []struct {
		Path   string `json:"path"`
		Exists bool   `json:"exists"`
	} `json:"sidecars"`
}

func parseSidecarPaths(rawJSON []byte, stageDir string) ([]string, error) {
	var reports []sidecarReport
	if err := json.Unmarshal(rawJSON, &reports); err != nil {
		return nil, fmt.Errorf("parse mise lock --sidecars --json: %w", err)
	}
	locksRoot := filepath.Clean(filepath.Join(stageDir, "locks"))
	realLocks := fsx.EvalRealAncestor(locksRoot)
	seen := make(map[string]bool)
	var out []string
	for _, rep := range reports {
		for _, sc := range rep.Sidecars {
			if !sc.Exists {
				return nil, fmt.Errorf("missing sidecar directory: %s", sc.Path)
			}
			absPath := sc.Path
			if !filepath.IsAbs(absPath) {
				absPath = filepath.Join(stageDir, absPath)
			}
			absPath = fsx.EvalRealAncestor(absPath)
			rel, ok := fsx.RelWithin(realLocks, absPath)
			if !ok || rel == "." {
				return nil, fmt.Errorf("invalid sidecar path outside locks/: %s", sc.Path)
			}
			slashRel := filepath.ToSlash(rel)
			if !seen[slashRel] {
				seen[slashRel] = true
				out = append(out, slashRel)
			}
		}
	}
	slices.Sort(out)
	return out, nil
}

func replaceExactLocks(srcLocksRoot, dstExactLocks string, rels []string) error {
	if len(rels) == 0 {
		return os.RemoveAll(dstExactLocks)
	}
	parent := filepath.Dir(dstExactLocks)
	staging, err := os.MkdirTemp(parent, ".exact_locks.tmp-*")
	if err != nil {
		return err
	}
	if err := os.Chmod(staging, 0o755); err != nil { //nolint:gosec // G302: staging is a repo directory (exact_locks), not a secret file.
		_ = os.RemoveAll(staging)
		return err
	}
	keepStaging := false
	defer func() {
		if !keepStaging {
			_ = os.RemoveAll(staging)
		}
	}()
	for _, rel := range rels {
		native := filepath.FromSlash(rel)
		if err := repoops.CopyRegularDir(filepath.Join(srcLocksRoot, native), filepath.Join(staging, native)); err != nil {
			return err
		}
	}
	backup := ""
	if _, statErr := os.Lstat(dstExactLocks); statErr == nil {
		backup = dstExactLocks + ".bak"
		_ = os.RemoveAll(backup)
		if err := os.Rename(dstExactLocks, backup); err != nil {
			return err
		}
	}
	if err := os.Rename(staging, dstExactLocks); err != nil {
		if backup != "" {
			_ = os.Rename(backup, dstExactLocks)
		}
		return err
	}
	keepStaging = true
	if backup != "" {
		_ = os.RemoveAll(backup)
	}
	return nil
}

func runMise(ctx context.Context, r runner.OSRunner, timeout time.Duration, dir string, env map[string]string, bin string, args ...string) (string, error) {
	res, err := r.Run(ctx, append([]string{bin}, args...), runner.RunOptions{
		Dir:      dir,
		Env:      env,
		UnsetEnv: append(runner.LocalGitEnvVars(), "MISE_IGNORED_CONFIG_PATHS"),
		Timeout:  timeout,
	})
	if err != nil {
		return "", fmt.Errorf("mise %s: %w", strings.Join(args, " "), err)
	}
	if res.ReturnCode != 0 {
		return res.Stdout, fmt.Errorf("mise %s exited %d\nstdout:\n%s\nstderr:\n%s",
			strings.Join(args, " "), res.ReturnCode, res.Stdout, res.Stderr)
	}
	return res.Stdout, nil
}

func syncGlobalLock(ctx context.Context, root string, bump bool, out io.Writer) error {
	r := runner.NewOSRunner()
	miseBin, ok := r.Which("mise")
	if !ok {
		return errors.New("locate mise: not found on PATH")
	}
	physRoot := fsx.EvalReal(root)
	source := filepath.Join(physRoot, "dot_config", "mise")
	wsRaw, err := os.MkdirTemp("", "dot-ops-mise-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(wsRaw) }()
	ws := fsx.EvalReal(wsRaw)
	cfg, err := repoops.StageGlobalMise(root, ws)
	if err != nil {
		return err
	}
	env := repoops.IsolatedGlobalMiseEnv(ws, cfg, physRoot, "0")

	lockArgs := []string{"lock", "--global", "--yes"}
	if bump {
		lockArgs = append(lockArgs, "--bump")
	}
	if _, err := runMise(ctx, r, 600*time.Second, cfg, env, miseBin, lockArgs...); err != nil {
		return err
	}
	if _, err := runMise(ctx, r, 120*time.Second, cfg, env, miseBin, "lock", "--global", "--check"); err != nil {
		return err
	}
	scOut, err := runMise(ctx, r, 60*time.Second, cfg, env, miseBin, "lock", "--global", "--sidecars", "--json")
	if err != nil {
		return err
	}
	rels, err := parseSidecarPaths([]byte(scOut), cfg)
	if err != nil {
		return err
	}
	lockBytes, err := fsx.ReadRootFile(cfg, "mise.lock")
	if err != nil {
		return err
	}
	if err := fsx.WriteAtomicFile(filepath.Join(source, "mise.lock"), lockBytes, 0o644); err != nil {
		return err
	}
	if err := replaceExactLocks(filepath.Join(cfg, "locks"), filepath.Join(source, "exact_locks"), rels); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "synced dot_config/mise/mise.lock and %d sidecar(s)\n", len(rels))
	return nil
}
