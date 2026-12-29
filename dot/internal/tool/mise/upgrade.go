// Package mise implements project mise lock-first upgrade helpers.
package mise

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

const (
	outdatedTimeout    = 120 * time.Second
	lockInstallTimeout = 600 * time.Second
)

// UpgradeOptions configures `dot tool mise upgrade`.
type UpgradeOptions struct {
	Dir     string
	Exclude []string
	DryRun  bool
	AsJSON  bool
}

// UpgradeReport is the structured JSON payload emitted by `dot tool mise upgrade --json`.
type UpgradeReport struct {
	Dir      string   `json:"dir"`
	Specs    []string `json:"specs"`
	Upgraded []string `json:"upgraded"`
	DryRun   bool     `json:"dry_run"`
	UpToDate bool     `json:"up_to_date"`
}

type outdatedEntry struct {
	Bump   string `json:"bump"`
	Latest string `json:"latest"`
}

const maxMiseLockFileBytes = 16 << 20

type fileSnapshot struct {
	rel    string
	exists bool
	data   []byte
	mode   os.FileMode
}

func captureSnapshot(dirRoot *os.Root, rel string) (fileSnapshot, error) {
	info, err := dirRoot.Lstat(rel)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fileSnapshot{rel: rel, exists: false}, nil
		}
		return fileSnapshot{}, err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return fileSnapshot{}, fmt.Errorf("refusing symlinked %s", rel)
	}
	if !info.Mode().IsRegular() {
		return fileSnapshot{}, fmt.Errorf("%s must be a regular file", rel)
	}
	data, err := fsx.ReadRootFileBounded(dirRoot, rel, maxMiseLockFileBytes)
	if err != nil {
		return fileSnapshot{}, err
	}
	return fileSnapshot{rel: rel, exists: true, data: data, mode: info.Mode().Perm()}, nil
}

func restoreSnapshots(dirRoot *os.Root, snaps []fileSnapshot) error {
	var rerrs []error
	for _, s := range snaps {
		if s.rel == "" {
			continue
		}
		if !s.exists {
			if err := dirRoot.Remove(s.rel); err != nil && !errors.Is(err, os.ErrNotExist) {
				rerrs = append(rerrs, fmt.Errorf("remove %s: %w", filepath.Base(s.rel), err))
			}
			continue
		}
		if err := fsx.WriteRootAtomic(dirRoot, s.rel, s.data, s.mode); err != nil {
			rerrs = append(rerrs, fmt.Errorf("restore %s: %w", filepath.Base(s.rel), err))
		}
	}
	return errors.Join(rerrs...)
}

func isSafeControlFree(s string) bool {
	if s == "" || strings.HasPrefix(s, "-") {
		return false
	}
	for _, r := range s {
		if r <= 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func isSafeToolName(s string) bool {
	if !isSafeControlFree(s) {
		return false
	}
	if !strings.ContainsRune(s, '@') {
		return true
	}
	backend, rest, hasColon := strings.Cut(s, ":")
	if !hasColon || backend == "" || !strings.HasPrefix(rest, "@") || strings.Count(rest, "@") != 1 {
		return false
	}
	scope, pkg, hasSlash := strings.Cut(rest[1:], "/")
	return hasSlash && scope != "" && pkg != "" && !strings.ContainsRune(pkg, '/')
}

func isSafeToolVersion(s string) bool {
	return isSafeControlFree(s) && !strings.ContainsRune(s, '@')
}

// ParseOutdated converts `mise outdated --bump --no-global --json` output into sorted tool@version specs.
func ParseOutdated(raw []byte, exclude []string) ([]string, error) {
	var outdated map[string]outdatedEntry
	if err := json.Unmarshal(raw, &outdated); err != nil {
		return nil, fmt.Errorf("parse mise outdated JSON: %w", err)
	}
	excluded := make(map[string]struct{}, len(exclude))
	for _, name := range exclude {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			excluded[trimmed] = struct{}{}
		}
	}
	specs := make([]string, 0, len(outdated))
	for name, entry := range outdated {
		if _, skip := excluded[name]; skip {
			continue
		}
		version := strings.TrimSpace(entry.Bump)
		if version == "" {
			version = strings.TrimSpace(entry.Latest)
		}
		if version == "" {
			continue
		}
		if !isSafeToolName(name) {
			return nil, fmt.Errorf("invalid tool name in mise outdated JSON: %q", name)
		}
		if !isSafeToolVersion(version) {
			return nil, fmt.Errorf("invalid version for %s in mise outdated JSON: %q", name, version)
		}
		specs = append(specs, name+"@"+version)
	}
	slices.Sort(specs)
	return specs, nil
}

type dirSnapshot struct {
	exists bool
	files  []fileSnapshot
}

func checkMiseLockDir(dirRoot *os.Root) (bool, error) {
	for _, rel := range []string{".mise", filepath.Join(".mise", "locks")} {
		info, err := dirRoot.Lstat(rel)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return false, nil
			}
			return false, err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return false, fmt.Errorf("refusing symlinked %s directory", rel)
		}
		if !info.IsDir() {
			return false, fmt.Errorf("%s is not a directory", rel)
		}
	}
	return true, nil
}

func captureDirSnapshot(dirRoot *os.Root) (dirSnapshot, error) {
	exists, err := checkMiseLockDir(dirRoot)
	if err != nil || !exists {
		return dirSnapshot{exists: false}, err
	}
	snap := dirSnapshot{exists: true}
	const locksRel = ".mise/locks"
	err = fs.WalkDir(dirRoot.FS(), locksRel, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("refusing symlink inside .mise/locks: %s", p)
		}
		if d.IsDir() {
			return nil
		}
		nativeRel := filepath.FromSlash(p)
		info, serr := dirRoot.Lstat(nativeRel)
		if serr != nil {
			return serr
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("refusing symlink inside .mise/locks: %s", p)
		}
		data, rerr := fsx.ReadRootFileBounded(dirRoot, nativeRel, maxMiseLockFileBytes)
		if rerr != nil {
			return rerr
		}
		snap.files = append(snap.files, fileSnapshot{rel: nativeRel, exists: true, data: data, mode: info.Mode().Perm()})
		return nil
	})
	if err != nil {
		return dirSnapshot{}, err
	}
	return snap, nil
}

func restoreDirSnapshot(dirRoot *os.Root, snap dirSnapshot) error {
	if _, err := checkMiseLockDir(dirRoot); err != nil {
		return err
	}
	locksRel := filepath.Join(".mise", "locks")
	if err := dirRoot.RemoveAll(locksRel); err != nil {
		return fmt.Errorf("clear %s: %w", locksRel, err)
	}
	if !snap.exists {
		return nil
	}
	if err := dirRoot.MkdirAll(locksRel, 0o755); err != nil {
		return fmt.Errorf("recreate %s: %w", locksRel, err)
	}
	var restoreErrs []error
	for _, f := range snap.files {
		if err := fsx.WriteRootAtomic(dirRoot, f.rel, f.data, f.mode); err != nil {
			restoreErrs = append(restoreErrs, fmt.Errorf("restore %s: %w", f.rel, err))
		}
	}
	return errors.Join(restoreErrs...)
}

func formatStepError(step string, res runner.CommandResult) error {
	msg := runner.DiagnosticTail(res.Stderr, 300)
	if msg != "" {
		return fmt.Errorf("mise %s failed (exit %d): %s", step, res.ReturnCode, msg)
	}
	return fmt.Errorf("mise %s failed (exit %d)", step, res.ReturnCode)
}

func emitUpgradeReport(st *app.State, opts UpgradeOptions, rep UpgradeReport, text string) error {
	if opts.AsJSON {
		return report.WriteJSON(st.Stdout, rep)
	}
	_, err := fmt.Fprintln(st.Stdout, text)
	return err
}

func withRollback(dirRoot *os.Root, origErr error, snaps []fileSnapshot, lockDirSnap dirSnapshot) error {
	var rerrs []error
	if rerr := restoreSnapshots(dirRoot, snaps); rerr != nil {
		rerrs = append(rerrs, rerr)
	}
	if rerr := restoreDirSnapshot(dirRoot, lockDirSnap); rerr != nil {
		rerrs = append(rerrs, rerr)
	}
	if len(rerrs) > 0 {
		return fmt.Errorf("%w (rollback failed: %w)", origErr, errors.Join(rerrs...))
	}
	return origErr
}

// RunUpgrade locks bumped project mise tool versions before installing them under locked mode.
func RunUpgrade(ctx context.Context, st *app.State, opts UpgradeOptions) error {
	if err := st.RequireTools([][]string{{"mise"}}); err != nil {
		return err
	}
	dir := opts.Dir
	if dir == "" {
		dir = "."
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", dir, err)
	}
	realDir := fsx.EvalReal(absDir)
	dirRoot, err := os.OpenRoot(realDir)
	if err != nil {
		return fmt.Errorf("open %s: %w", dir, err)
	}
	defer func() { _ = dirRoot.Close() }()
	tomlSnap, serr := captureSnapshot(dirRoot, "mise.toml")
	if serr != nil {
		return fmt.Errorf("snapshot mise.toml before upgrade: %w", serr)
	}
	if !tomlSnap.exists {
		return fmt.Errorf("mise.toml not found in %s", dir)
	}
	ceiling := filepath.Dir(realDir)
	baseEnv := map[string]string{"MISE_CEILING_PATHS": ceiling}
	lockEnv := map[string]string{"MISE_CEILING_PATHS": ceiling, "MISE_LOCKED": "1"}
	outdatedRes, err := st.Runner.Run(ctx, []string{"mise", "outdated", "--bump", "--no-global", "--json"}, runner.RunOptions{
		Dir:     realDir,
		Env:     baseEnv,
		Timeout: outdatedTimeout,
	})
	if err != nil {
		return fmt.Errorf("check outdated mise tools: %w", err)
	}
	if outdatedRes.ReturnCode != 0 {
		return formatStepError("outdated", outdatedRes)
	}
	specs, err := ParseOutdated([]byte(outdatedRes.Stdout), opts.Exclude)
	if err != nil {
		return err
	}
	if len(specs) == 0 {
		return emitUpgradeReport(st, opts, UpgradeReport{
			Dir:      dir,
			Specs:    []string{},
			Upgraded: []string{},
			UpToDate: true,
		}, "all mise tools are up to date")
	}
	if opts.DryRun {
		return emitUpgradeReport(st, opts, UpgradeReport{
			Dir:      dir,
			Specs:    specs,
			Upgraded: []string{},
			DryRun:   true,
		}, "would upgrade mise tools: "+strings.Join(specs, ", "))
	}
	lockSnap, serr := captureSnapshot(dirRoot, "mise.lock")
	if serr != nil {
		return fmt.Errorf("snapshot mise.lock before upgrade: %w", serr)
	}
	snaps := []fileSnapshot{tomlSnap, lockSnap}
	lockDirSnap, serr := captureDirSnapshot(dirRoot)
	if serr != nil {
		return fmt.Errorf("snapshot .mise/locks before upgrade: %w", serr)
	}
	lockArgs := append([]string{"mise", "lock", "--yes"}, specs...)
	lockRes, err := st.Runner.Run(ctx, lockArgs, runner.RunOptions{
		Dir:     realDir,
		Env:     baseEnv,
		Timeout: lockInstallTimeout,
	})
	if err != nil {
		return withRollback(dirRoot, fmt.Errorf("lock upgraded mise tools: %w", err), snaps, lockDirSnap)
	}
	if lockRes.ReturnCode != 0 {
		return withRollback(dirRoot, formatStepError("lock", lockRes), snaps, lockDirSnap)
	}
	installRes, err := st.Runner.Run(ctx, []string{"mise", "install", "--locked"}, runner.RunOptions{
		Dir:     realDir,
		Env:     lockEnv,
		Timeout: lockInstallTimeout,
	})
	if err != nil {
		return withRollback(dirRoot, fmt.Errorf("install upgraded mise tools: %w", err), snaps, lockDirSnap)
	}
	if installRes.ReturnCode != 0 {
		return withRollback(dirRoot, formatStepError("install", installRes), snaps, lockDirSnap)
	}
	return emitUpgradeReport(st, opts, UpgradeReport{
		Dir:      dir,
		Specs:    specs,
		Upgraded: specs,
	}, "upgraded mise tools: "+strings.Join(specs, ", "))
}
