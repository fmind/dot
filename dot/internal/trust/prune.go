package trust

import (
	"path/filepath"
	"slices"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/fsx"
)

func buildPruneSet(entries []AuditEntry) (pruned []PrunedEntry, shouldPrune func(string) bool) {
	prunePaths := make(map[string]struct{})
	pruned = make([]PrunedEntry, 0)
	for _, e := range entries {
		if e.Status != "ok" {
			pruned = append(pruned, PrunedEntry{Path: e.Path, Reason: e.Status, Harnesses: e.Harnesses})
			prunePaths[e.Path] = struct{}{}
			if filepath.IsAbs(e.Path) {
				prunePaths[fsx.EvalRealAncestor(e.Path)] = struct{}{}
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
		_, ok := prunePaths[fsx.EvalRealAncestor(raw)]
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
	write := !opts.DryRun
	if len(pruned) > 0 {
		if err := applyPruneHarnesses(home, audit.Harnesses, write, shouldPrune); err != nil {
			return err
		}
	}
	mode := "prune"
	if opts.DryRun {
		mode = "dry_run"
	}
	if opts.AsJSON {
		return writePruneJSON(s.Stdout, mode, audit.Harnesses, pruned)
	}
	return writePruneText(s, home, pruned, opts.DryRun, opts.Quiet)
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
