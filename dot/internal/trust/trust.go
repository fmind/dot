// Package trust manages additive folder trust across Antigravity, Copilot, and Pi configurations.
package trust

import (
	"context"
	"errors"
	"io"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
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

// CheckOptions configures `dot trust check`.
type CheckOptions struct {
	Targets []string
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
	Missing   []string `json:"missing,omitempty"`
}

type trustJSONReport struct {
	Mode            string         `json:"mode"`
	Passed          bool           `json:"passed"`
	Harnesses       []string       `json:"harnesses"`
	Folders         []folderReport `json:"folders"`
	Projects        []string       `json:"projects,omitempty"`
	MissingProjects []string       `json:"missing_projects,omitempty"`
	Skipped         []string       `json:"skipped,omitempty"`
}

type detectedHarnesses struct {
	names  []string
	stores []harnessStore
	hasAgy bool
}

func resolveListOrPruneHome(s *app.State) (string, error) {
	rawHome, err := s.ResolveHome()
	if err != nil {
		return "", err
	}
	return fsx.EvalReal(rawHome), nil
}

// RunList lists existing harness trust entries and Antigravity projects.
func RunList(s *app.State, opts ListOptions) error {
	home, err := resolveListOrPruneHome(s)
	if err != nil {
		return err
	}
	return executeList(s, home, opts)
}

// RunPrune removes stale, temp, and local forbidden trust entries across harnesses.
func RunPrune(s *app.State, opts PruneOptions) error {
	home, err := resolveListOrPruneHome(s)
	if err != nil {
		return err
	}
	return executePrune(s, home, opts)
}

type trustScope struct {
	home        string
	agyProjects []string
	folders     []string
	skipped     []string
	detected    detectedHarnesses
}

func prepareTrustScope(ctx context.Context, s *app.State, targets []string) (trustScope, error) {
	if len(targets) == 0 {
		targets = []string{"."}
	}
	cfg, err := s.Config()
	if err != nil {
		return trustScope{}, err
	}
	rawHome, err := s.ResolveHome()
	if err != nil {
		return trustScope{}, err
	}
	home := fsx.EvalReal(rawHome)
	folders, skipped, err := collectTrustTargets(ctx, s, targets, home, forbiddenSet(home), cfg.Trust.GitHubOwners)
	if err != nil {
		return trustScope{}, err
	}
	detected, err := detectHarnesses(home)
	if err != nil {
		return trustScope{}, err
	}
	return trustScope{
		home:        home,
		agyProjects: cfg.Trust.AgyProjects,
		folders:     folders,
		skipped:     skipped,
		detected:    detected,
	}, nil
}

// RunApply registers folder trust and Antigravity projects across installed harnesses.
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
		return writeNoHarnesses(s, mode, false, opts.AsJSON, opts.Quiet, scope.skipped, color)
	}
	addedByHarness, projects, err := applyHarnessTrust(scope.home, scope.folders, scope.agyProjects, scope.detected, !opts.DryRun)
	if err != nil {
		return err
	}
	folderReports := buildFolderReports(scope.folders, scope.detected.names, addedByHarness, opts.DryRun)
	if opts.AsJSON {
		return writeTrustApplyJSON(s.Stdout, mode, scope.detected.names, folderReports, projects, scope.skipped, opts.Quiet)
	}
	return printTrustReport(s.Stdout, scope.home, folderReports, projects, scope.skipped, opts.DryRun, opts.Quiet, color)
}

// RunCheck verifies folder trust and Antigravity projects across installed harnesses.
func RunCheck(ctx context.Context, s *app.State, opts CheckOptions) error {
	if slices.Contains(opts.Targets, "all") {
		return errs.NewUsage("cannot combine check with 'all'")
	}
	scope, err := prepareTrustScope(ctx, s, opts.Targets)
	if err != nil {
		return err
	}
	if len(scope.detected.names) == 0 {
		return writeNoHarnesses(s, "check", true, opts.AsJSON, opts.Quiet, scope.skipped, s.UseColor(s.Stdout))
	}
	return executeCheck(s, scope.folders, scope.agyProjects, scope.detected, scope.home, opts)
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
			if store.name == "agy" {
				d.hasAgy = true
			}
		}
	}
	return d, nil
}

func writeNoHarnesses(s *app.State, mode string, check, asJSON, quiet bool, skipped []string, color bool) error {
	if asJSON {
		var shownSkipped []string
		if !quiet {
			shownSkipped = skipped
		}
		if err := report.WriteJSON(s.Stdout, trustJSONReport{
			Mode:      mode,
			Passed:    !check,
			Harnesses: []string{},
			Folders:   []folderReport{},
			Skipped:   shownSkipped,
		}); err != nil {
			return err
		}
	} else if !quiet {
		if _, err := io.WriteString(s.Stdout, report.Style("○ No agent harness state found; nothing to trust yet.", "dim", color)+"\n"); err != nil {
			return err
		}
	}
	if check {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

func writeTrustApplyJSON(w io.Writer, mode string, harnesses []string, folderReports []folderReport, projects, skipped []string, quiet bool) error {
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
		Projects:  projects,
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

func applyHarnessTrust(home string, folders, agyProjects []string, d detectedHarnesses, write bool) (map[string]map[string]struct{}, []string, error) {
	addedByHarness, writes, err := planHarnessFolders(home, folders, d)
	if err != nil {
		return nil, nil, err
	}
	var projects []string
	if d.hasAgy {
		var projWrites []plannedTrustWrite
		projects, projWrites, err = planAgyProjects(folders, agyProjects, home)
		if err != nil {
			return nil, nil, err
		}
		writes = append(writes, projWrites...)
	}
	if write {
		for _, pw := range writes {
			if err := pw.apply(home); err != nil {
				return nil, nil, err
			}
		}
	}
	return addedByHarness, projects, nil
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

func printTrustReport(w io.Writer, home string, folderReports []folderReport, projects, skipped []string, dryRun, quiet, color bool) error {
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
	projVerb := "added to agy Remote Control projects"
	if dryRun {
		projVerb = "would add to agy Remote Control projects"
	}
	for _, p := range projects {
		display := report.DisplayPathInHome(p, home)
		if _, err := io.WriteString(w, report.Style("+", "pass", color)+" "+report.Style(display, "bold", color)+": "+projVerb+"\n"); err != nil {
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

func buildTrustReports(folders, harnesses []string, missingMap map[string]map[string]struct{}, quiet bool) (shown []folderReport, allOK bool) {
	allOK = true
	shown = make([]folderReport, 0, len(folders))
	for _, f := range folders {
		var missing []string
		for _, h := range harnesses {
			if _, isMissing := missingMap[h][f]; isMissing {
				missing = append(missing, h)
			}
		}
		if len(missing) > 0 {
			allOK = false
			shown = append(shown, folderReport{Path: f, Status: "missing", Missing: missing})
		} else if !quiet {
			shown = append(shown, folderReport{Path: f, Status: "trusted", Harnesses: harnesses})
		}
	}
	return shown, allOK
}

func writeTrustCheckText(s *app.State, home string, harnesses []string, shown []folderReport, missingProjects []string) error {
	color := s.UseColor(s.Stdout)
	for _, fr := range shown {
		display := report.DisplayPathInHome(fr.Path, home)
		var line string
		if fr.Status == "missing" {
			line = report.Style("-", "warn", color) + " " + report.Style(display, "bold", color) + ": not trusted in " + strings.Join(fr.Missing, ", ") + "\n"
		} else {
			line = report.Style("✓", "pass", color) + " " + report.Style(display, "bold", color) + ": trusted in " + strings.Join(harnesses, ", ") + "\n"
		}
		if _, err := io.WriteString(s.Stdout, line); err != nil {
			return err
		}
	}
	for _, p := range missingProjects {
		display := report.DisplayPathInHome(p, home)
		line := report.Style("-", "warn", color) + " " + report.Style(display, "bold", color) + ": not registered in agy Remote Control projects\n"
		if _, err := io.WriteString(s.Stdout, line); err != nil {
			return err
		}
	}
	return nil
}

func executeCheck(s *app.State, folders, agyProjects []string, d detectedHarnesses, home string, opts CheckOptions) error {
	missingMap, _, err := planHarnessFolders(home, folders, d)
	if err != nil {
		return err
	}
	var missingProjects []string
	if d.hasAgy {
		missingProjects, _, err = planAgyProjects(folders, agyProjects, home)
		if err != nil {
			return err
		}
	}
	shown, allOK := buildTrustReports(folders, d.names, missingMap, opts.Quiet)
	if len(missingProjects) > 0 {
		allOK = false
	}
	if opts.AsJSON {
		if err := report.WriteJSON(s.Stdout, trustJSONReport{
			Mode:            "check",
			Passed:          allOK,
			Harnesses:       d.names,
			Folders:         shown,
			MissingProjects: missingProjects,
		}); err != nil {
			return err
		}
	} else if err := writeTrustCheckText(s, home, d.names, shown, missingProjects); err != nil {
		return err
	}
	if !allOK {
		return &errs.SilentExitError{Code: 1}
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

// fullMatch mirrors Python's Path.full_match semantics, supporting ** across path segments.
func fullMatch(target, pattern string) bool {
	tParts := splitClean(filepath.ToSlash(target))
	pParts := splitClean(filepath.ToSlash(pattern))
	return matchSegments(tParts, pParts)
}

func splitClean(p string) []string {
	cleaned := path.Clean(p)
	trimmed := strings.Trim(cleaned, "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

func matchSegments(tParts, pParts []string) bool {
	tLen, pLen := len(tParts), len(pParts)
	// dp[j] tracks whether pParts[j:] matches tParts[i:] for the current i.
	dp := make([]bool, pLen+1)
	dp[pLen] = true
	for j := pLen - 1; j >= 0 && pParts[j] == "**"; j-- {
		dp[j] = true
	}
	for i := tLen - 1; i >= 0; i-- {
		next := make([]bool, pLen+1)
		for j := pLen - 1; j >= 0; j-- {
			if pParts[j] == "**" {
				// Match zero segments (next[j+1]) or consume tParts[i] (dp[j]).
				next[j] = next[j+1] || dp[j]
				continue
			}
			ok, err := path.Match(pParts[j], tParts[i])
			next[j] = err == nil && ok && dp[j+1]
		}
		dp = next
	}
	return dp[0]
}
