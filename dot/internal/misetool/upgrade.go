// Package misetool implements lock-first project mise tool upgrade helpers.
package misetool

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	dotcli "github.com/fmind/dot/dot/internal/cli"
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

type fileSnapshot struct {
	path   string
	exists bool
	data   []byte
	mode   os.FileMode
}

func captureSnapshot(path string) (fileSnapshot, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fileSnapshot{path: path, exists: false}, nil
		}
		return fileSnapshot{}, err
	}
	if !info.Mode().IsRegular() {
		return fileSnapshot{}, nil
	}
	data, err := os.ReadFile(path) //nolint:gosec // G304: snapshots caller-specified mise.toml/mise.lock for rollback
	if err != nil {
		return fileSnapshot{}, err
	}
	return fileSnapshot{path: path, exists: true, data: data, mode: info.Mode().Perm()}, nil
}

func restoreSnapshots(snaps []fileSnapshot) error {
	var errs []error
	for _, s := range snaps {
		if s.path == "" {
			continue
		}
		if !s.exists {
			if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, fmt.Errorf("remove %s: %w", filepath.Base(s.path), err))
			}
			continue
		}
		if err := fsx.WriteAtomicFile(s.path, s.data, s.mode); err != nil {
			errs = append(errs, fmt.Errorf("restore %s: %w", filepath.Base(s.path), err))
		}
	}
	return errors.Join(errs...)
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
		specs = append(specs, name+"@"+version)
	}
	slices.Sort(specs)
	return specs, nil
}

func formatStepError(step string, res runner.CommandResult) error {
	msg := strings.TrimSpace(res.Stderr)
	if msg != "" {
		return fmt.Errorf("mise %s failed (exit %d): %s", step, res.ReturnCode, msg)
	}
	return fmt.Errorf("mise %s failed (exit %d)", step, res.ReturnCode)
}

func emitUpgradeReport(st *dotcli.State, opts UpgradeOptions, rep UpgradeReport, text string) error {
	if opts.AsJSON {
		return report.WriteJSON(st.Stdout, rep)
	}
	_, err := fmt.Fprintln(st.Stdout, text)
	return err
}

func withRollback(origErr error, snaps []fileSnapshot) error {
	if rerr := restoreSnapshots(snaps); rerr != nil {
		return fmt.Errorf("%w (rollback failed: %w)", origErr, rerr)
	}
	return origErr
}

// RunUpgrade locks bumped project mise tool versions before installing them under locked mode.
func RunUpgrade(ctx context.Context, st *dotcli.State, opts UpgradeOptions) error {
	if err := st.RequireTools([][]string{{"mise"}}); err != nil {
		return err
	}
	dir := opts.Dir
	if dir == "" {
		dir = "."
	}
	outdatedRes, err := st.Runner.Run(ctx, []string{"mise", "outdated", "--bump", "--no-global", "--json"}, runner.RunOptions{
		Dir:     dir,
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
	snaps := make([]fileSnapshot, 0, 2)
	for _, name := range []string{"mise.toml", "mise.lock"} {
		snap, serr := captureSnapshot(filepath.Join(dir, name))
		if serr != nil {
			return fmt.Errorf("snapshot %s before upgrade: %w", name, serr)
		}
		if snap.exists || name == "mise.lock" {
			snaps = append(snaps, snap)
		}
	}
	lockArgs := append([]string{"mise", "lock", "--yes"}, specs...)
	lockRes, err := st.Runner.Run(ctx, lockArgs, runner.RunOptions{
		Dir:     dir,
		Timeout: lockInstallTimeout,
	})
	if err != nil {
		return withRollback(fmt.Errorf("lock upgraded mise tools: %w", err), snaps)
	}
	if lockRes.ReturnCode != 0 {
		return withRollback(formatStepError("lock", lockRes), snaps)
	}
	installRes, err := st.Runner.Run(ctx, []string{"mise", "install"}, runner.RunOptions{
		Dir:     dir,
		Timeout: lockInstallTimeout,
	})
	if err != nil {
		return withRollback(fmt.Errorf("install upgraded mise tools: %w", err), snaps)
	}
	if installRes.ReturnCode != 0 {
		return withRollback(formatStepError("install", installRes), snaps)
	}
	return emitUpgradeReport(st, opts, UpgradeReport{
		Dir:      dir,
		Specs:    specs,
		Upgraded: specs,
	}, "upgraded mise tools: "+strings.Join(specs, ", "))
}
