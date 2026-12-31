// Package trust manages additive folder trust across Antigravity, Copilot, and Pi configurations.
package trust

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
)

const (
	agySettingsRel   = ".gemini/antigravity-cli/settings.json"
	copilotConfigRel = ".copilot/config.json"
	piTrustRel       = ".pi/agent/trust.json"
)

// ApplyOptions configures `dot trust`.
type ApplyOptions struct {
	Targets []string
	DryRun  bool
	AsJSON  bool
	Quiet   bool
}

// ListOptions configures `dot trust list`.
type ListOptions struct {
	AsJSON bool
	Quiet  bool
}

// PruneOptions configures `dot trust prune`.
type PruneOptions struct {
	DryRun bool
	AsJSON bool
	Quiet  bool
}

type folderReport struct {
	Path      string   `json:"path"`
	Status    string   `json:"status"`
	Harnesses []string `json:"harnesses,omitempty"`
}

type trustJSONReport struct {
	Mode      string         `json:"mode"`
	Passed    bool           `json:"passed"`
	Harnesses []string       `json:"harnesses"`
	Folders   []folderReport `json:"folders"`
	Skipped   []string       `json:"skipped,omitempty"`
}

type detectedHarnesses struct {
	names  []string
	stores []harnessStore
}

func resolveListOrPruneHome(s *app.State) (string, error) {
	rawHome, err := s.ResolveHome()
	if err != nil {
		return "", err
	}
	return fsx.EvalReal(rawHome), nil
}

// RunList lists existing harness trust entries.
func RunList(s *app.State, opts ListOptions) error {
	home, err := resolveListOrPruneHome(s)
	if err != nil {
		return err
	}
	return executeList(s, home, opts)
}

// RunPrune removes stale, temp, and forbidden trust entries across harnesses.
func RunPrune(s *app.State, opts PruneOptions) error {
	home, err := resolveListOrPruneHome(s)
	if err != nil {
		return err
	}
	return executePrune(s, home, opts)
}

type trustScope struct {
	home     string
	folders  []string
	skipped  []string
	detected detectedHarnesses
}

func prepareTrustScope(ctx context.Context, s *app.State, targets []string) (trustScope, error) {
	if len(targets) == 0 {
		targets = []string{"."}
	}
	var owners []string
	if slices.Contains(targets, "all") {
		cfg, err := s.Config()
		if err != nil {
			return trustScope{}, err
		}
		owners = cfg.Trust.GitHubOwners
	}
	rawHome, err := s.ResolveHome()
	if err != nil {
		return trustScope{}, err
	}
	home := fsx.EvalReal(rawHome)
	folders, skipped, err := collectTrustTargets(ctx, s, targets, home, forbiddenSet(home), owners)
	if err != nil {
		return trustScope{}, err
	}
	detected, err := detectHarnesses(home)
	if err != nil {
		return trustScope{}, err
	}
	return trustScope{
		home:     home,
		folders:  folders,
		skipped:  skipped,
		detected: detected,
	}, nil
}

// RunApply registers folder trust across installed harnesses.
func RunApply(ctx context.Context, s *app.State, opts ApplyOptions) error {
	scope, err := prepareTrustScope(ctx, s, opts.Targets)
	if err != nil {
		return err
	}
	color := s.UseColor(s.Stdout)
	mode := "apply"
	if opts.DryRun {
		mode = "dry_run"
	}
	if len(scope.detected.names) == 0 {
		return writeNoHarnesses(s, mode, opts.AsJSON, opts.Quiet, scope.skipped, color)
	}
	addedByHarness, err := applyHarnessTrust(scope.home, scope.folders, scope.detected, !opts.DryRun)
	if err != nil {
		return err
	}
	folderReports := buildFolderReports(scope.folders, scope.detected.names, addedByHarness, opts.DryRun)
	if opts.AsJSON {
		return writeTrustApplyJSON(s.Stdout, mode, scope.detected.names, folderReports, scope.skipped, opts.Quiet)
	}
	return printTrustReport(s.Stdout, scope.home, folderReports, scope.skipped, opts.DryRun, opts.Quiet, color)
}

func collectTrustTargets(ctx context.Context, s *app.State, targets []string, home string, forbidden map[string]struct{}, owners []string) (folders, skipped []string, err error) {
	selected := make(map[string]struct{})
	excluded := make(map[string]struct{})
	for _, t := range targets {
		found, skipList, err := targetFolders(ctx, s, t, home, forbidden, owners)
		if err != nil {
			return nil, nil, err
		}
		for _, f := range found {
			selected[f] = struct{}{}
		}
		for _, sk := range skipList {
			excluded[sk] = struct{}{}
		}
	}
	folders = make([]string, 0, len(selected))
	for f := range selected {
		if _, bad := forbidden[f]; bad {
			return nil, nil, errors.New("refusing to trust " + f + ": it contains the home directory")
		}
		folders = append(folders, f)
	}
	slices.Sort(folders)
	skipped = make([]string, 0)
	for sk := range excluded {
		if _, ok := selected[sk]; !ok {
			skipped = append(skipped, sk)
		}
	}
	slices.Sort(skipped)
	return folders, skipped, nil
}

func detectHarnesses(home string) (detectedHarnesses, error) {
	var d detectedHarnesses
	for _, store := range allHarnessStores {
		ok, err := store.installed(home)
		if err != nil {
			return d, err
		}
		if ok {
			d.stores = append(d.stores, store)
			d.names = append(d.names, store.name)
		}
	}
	return d, nil
}

func writeNoHarnesses(s *app.State, mode string, asJSON, quiet bool, skipped []string, color bool) error {
	if asJSON {
		var shownSkipped []string
		if !quiet {
			shownSkipped = skipped
		}
		return report.WriteJSON(s.Stdout, trustJSONReport{
			Mode:      mode,
			Passed:    true,
			Harnesses: []string{},
			Folders:   []folderReport{},
			Skipped:   shownSkipped,
		})
	}
	if !quiet {
		_, err := io.WriteString(s.Stdout, report.Style("○ No agent harness state found; nothing to trust yet.", "dim", color)+"\n")
		return err
	}
	return nil
}

func writeTrustApplyJSON(w io.Writer, mode string, harnesses []string, folderReports []folderReport, skipped []string, quiet bool) error {
	shown := make([]folderReport, 0, len(folderReports))
	for _, fr := range folderReports {
		if quiet && fr.Status == "already_trusted" {
			continue
		}
		shown = append(shown, fr)
	}
	var shownSkipped []string
	if !quiet {
		shownSkipped = skipped
	}
	return report.WriteJSON(w, trustJSONReport{
		Mode:      mode,
		Passed:    true,
		Harnesses: harnesses,
		Folders:   shown,
		Skipped:   shownSkipped,
	})
}

func planHarnessFolders(home string, folders []string, d detectedHarnesses) (map[string]map[string]struct{}, []plannedTrustWrite, error) {
	byHarness := make(map[string]map[string]struct{}, len(d.stores))
	var writes []plannedTrustWrite
	for _, store := range d.stores {
		changed, pw, err := store.planAdd(home, folders)
		if err != nil {
			return nil, nil, err
		}
		byHarness[store.name] = toSet(changed)
		if pw != nil {
			writes = append(writes, *pw)
		}
	}
	return byHarness, writes, nil
}

func applyHarnessTrust(home string, folders []string, d detectedHarnesses, write bool) (map[string]map[string]struct{}, error) {
	addedByHarness, writes, err := planHarnessFolders(home, folders, d)
	if err != nil {
		return nil, err
	}
	if write {
		for _, pw := range writes {
			if err := pw.apply(home); err != nil {
				return nil, err
			}
		}
	}
	return addedByHarness, nil
}

func buildFolderReports(folders, harnesses []string, addedByHarness map[string]map[string]struct{}, dryRun bool) []folderReport {
	folderReports := make([]folderReport, 0, len(folders))
	for _, f := range folders {
		var added []string
		for _, h := range harnesses {
			if _, ok := addedByHarness[h][f]; ok {
				added = append(added, h)
			}
		}
		st := "already_trusted"
		if len(added) > 0 {
			st = "trusted"
			if dryRun {
				st = "would_trust"
			}
		}
		folderReports = append(folderReports, folderReport{Path: f, Status: st, Harnesses: added})
	}
	return folderReports
}

func printTrustReport(w io.Writer, home string, folderReports []folderReport, skipped []string, dryRun, quiet, color bool) error {
	verb := "trusted in "
	if dryRun {
		verb = "would trust in "
	}
	for _, fr := range folderReports {
		if quiet && fr.Status == "already_trusted" {
			continue
		}
		display := report.DisplayPathInHome(fr.Path, home)
		var line string
		if len(fr.Harnesses) > 0 {
			line = report.Style("+", "pass", color) + " " + report.Style(display, "bold", color) + ": " + verb + strings.Join(fr.Harnesses, ", ") + "\n"
		} else {
			line = report.Style("✓", "dim", color) + " " + report.Style(display, "bold", color) + ": " + report.Style("already trusted", "dim", color) + "\n"
		}
		if _, err := io.WriteString(w, line); err != nil {
			return err
		}
	}
	if !quiet {
		for _, sk := range skipped {
			display := report.DisplayPathInHome(sk, home)
			if _, err := io.WriteString(w, report.Style("-", "warn", color)+" "+display+": "+report.Style("skipped (origin is not a github.com repository of trust.github_owners)", "dim", color)+"\n"); err != nil {
				return err
			}
		}
	}
	return nil
}

func toSet(items []string) map[string]struct{} {
	out := make(map[string]struct{}, len(items))
	for _, i := range items {
		out[i] = struct{}{}
	}
	return out
}
