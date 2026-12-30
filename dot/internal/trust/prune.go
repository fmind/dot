package trust

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
)

func removePrunedProjectFiles(home string, files []string) error {
	registry := filepath.Join(home, ".gemini", "config", "projects")
	if err := fsx.RejectSymlinkPath(registry, home, "project registry"); err != nil {
		return err
	}
	dirFD, _, err := fsx.OpenOwnedDir(registry)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	defer func() { _ = unix.Close(dirFD) }()
	for _, file := range files {
		if filepath.Base(file) != file || strings.ContainsAny(file, `/\`) {
			return fmt.Errorf("invalid project filename: %s", file)
		}
		var st unix.Stat_t
		if err := unix.Fstatat(dirFD, file, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		if st.Mode&unix.S_IFMT == unix.S_IFLNK {
			return fmt.Errorf("refusing symlinked project file: %s (%w)", file, fsx.ErrSymlink)
		}
		if st.Mode&unix.S_IFMT != unix.S_IFREG {
			return fmt.Errorf("refusing non-regular project file: %s (%w)", file, fsx.ErrNotRegular)
		}
		if !fsx.IsCurrentUID(st.Uid) {
			return fmt.Errorf("project file %s: %w", file, fsx.ErrOwnership)
		}
		if err := unix.Unlinkat(dirFD, file, 0); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func buildPruneSet(entries []AuditEntry) (pruned []PrunedEntry, shouldPrune func(string) bool) {
	prunePaths := make(map[string]struct{})
	pruned = make([]PrunedEntry, 0)
	for _, e := range entries {
		if e.Status != "ok" {
			pruned = append(pruned, PrunedEntry{Path: e.Path, Reason: e.Status, Harnesses: e.Harnesses})
			prunePaths[e.Path] = struct{}{}
			if filepath.IsAbs(e.Path) {
				prunePaths[fsx.EvalReal(e.Path)] = struct{}{}
			}
		}
	}
	shouldPrune = func(raw string) bool {
		if _, ok := prunePaths[raw]; ok {
			return true
		}
		if !filepath.IsAbs(raw) {
			return false
		}
		_, ok := prunePaths[fsx.EvalReal(raw)]
		return ok
	}
	return pruned, shouldPrune
}

func executePrune(s *app.State, home string, opts PruneOptions) error {
	audit, err := Audit(home)
	if err != nil {
		return err
	}
	pruned, shouldPrune := buildPruneSet(audit.Entries)
	prunedProjects := make([]string, 0)
	var manualForbidden []string
	for _, p := range audit.Projects {
		if p.Local && p.Status != "ok" {
			prunedProjects = append(prunedProjects, p.File)
		} else if !p.Local && p.Status == "forbidden" {
			manualForbidden = append(manualForbidden, p.File)
		}
	}
	write := !opts.DryRun
	if len(pruned) > 0 {
		if err := applyPruneHarnesses(home, audit.Harnesses, write, shouldPrune); err != nil {
			return err
		}
	}
	if write && len(prunedProjects) > 0 {
		if err := removePrunedProjectFiles(home, prunedProjects); err != nil {
			return err
		}
	}
	mode := "prune"
	if opts.DryRun {
		mode = "dry_run"
	}
	passed := len(manualForbidden) == 0
	if opts.AsJSON {
		if err := writePruneJSON(s.Stdout, mode, passed, opts.Quiet, audit.Harnesses, pruned, prunedProjects, manualForbidden); err != nil {
			return err
		}
	} else if err := writePruneText(s, home, pruned, prunedProjects, manualForbidden, opts.DryRun, opts.Quiet); err != nil {
		return err
	}
	if !passed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

func applyPruneHarnesses(home string, harnesses []string, write bool, shouldPrune func(string) bool) error {
	var writes []plannedTrustWrite
	for _, store := range allHarnessStores {
		if !slices.Contains(harnesses, store.name) {
			continue
		}
		pw, ok, err := store.planPrune(home, shouldPrune)
		if err != nil {
			return err
		}
		if ok {
			writes = append(writes, pw)
		}
	}
	if !write {
		return nil
	}
	for _, pw := range writes {
		if err := pw.apply(home); err != nil {
			return err
		}
	}
	return nil
}
