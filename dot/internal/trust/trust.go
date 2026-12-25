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

// Options configures `dot trust`.
type Options struct {
	Targets []string
	Check   bool
	DryRun  bool
	List    bool
	Prune   bool
	AsJSON  bool
	Quiet   bool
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

func trustMode(opts Options) string {
	if opts.Check {
		return "check"
	}
	if opts.DryRun {
		return "dry_run"
	}
	return "apply"
}

type detectedHarnesses struct {
	names   []string
	agy     bool
	copilot bool
	pi      bool
}

func runListOrPrune(s *app.State, opts Options) error {
	if s.ConfigExplicit {
		if _, err := s.Config(); err != nil {
			return err
		}
	}
	rawHome, err := s.ResolveHome()
	if err != nil {
		return err
	}
	home := fsx.EvalReal(rawHome)
	if opts.List {
		return runList(s, home, opts)
	}
	return runPrune(s, home, opts)
}

// Run registers, lists, prunes, or verifies folder trust and Antigravity projects across installed harnesses.
func Run(ctx context.Context, s *app.State, opts Options) error {
	if err := validateTrustOptions(opts); err != nil {
		return err
	}
	if opts.List || opts.Prune {
		return runListOrPrune(s, opts)
	}
	targets := opts.Targets
	if len(targets) == 0 {
		targets = []string{"."}
	}
	cfg, err := s.Config()
	if err != nil {
		return err
	}
	rawHome, err := s.ResolveHome()
	if err != nil {
		return err
	}
	home := fsx.EvalReal(rawHome)
	folders, skipped, err := collectTrustTargets(ctx, s, targets, home, forbiddenSet(home), cfg.Trust.GitHubOwners)
	if err != nil {
		return err
	}
	detected, err := detectHarnesses(home)
	if err != nil {
		return err
	}
	color := s.UseColor(s.Stdout)
	if len(detected.names) == 0 {
		return writeNoHarnesses(s, skipped, opts, color)
	}
	if opts.Check {
		return runCheck(s, folders, cfg.Trust.AgyProjects, detected, home, opts)
	}
	addedByHarness, projects, err := applyHarnessTrust(home, folders, cfg.Trust.AgyProjects, detected, !opts.DryRun)
	if err != nil {
		return err
	}
	folderReports := buildFolderReports(folders, detected.names, addedByHarness, opts.DryRun)
	if opts.AsJSON {
		return writeTrustApplyJSON(s.Stdout, detected.names, folderReports, projects, skipped, opts)
	}
	return printTrustReport(s.Stdout, folderReports, projects, skipped, opts, color)
}

func validateTrustOptions(opts Options) error {
	if opts.List {
		if opts.Check || opts.Prune || opts.DryRun {
			return errs.NewUsage("cannot combine --list with --check, --prune, or --dry-run")
		}
		if len(opts.Targets) > 0 {
			return errs.NewUsage("--list does not accept target paths")
		}
	}
	if opts.Prune {
		if opts.Check || opts.List {
			return errs.NewUsage("cannot combine --prune with --check or --list")
		}
		if len(opts.Targets) > 0 {
			return errs.NewUsage("--prune does not accept target paths")
		}
	}
	if opts.Check && opts.DryRun {
		return errs.NewUsage("cannot combine --check with --dry-run")
	}
	if opts.Check && slices.Contains(opts.Targets, "all") {
		return errs.NewUsage("cannot combine --check with 'all'")
	}
	return nil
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
	var err error
	if d.agy, err = harnessInstalled(agySettingsRel, home); err != nil {
		return d, err
	}
	if d.copilot, err = harnessInstalled(copilotConfigRel, home); err != nil {
		return d, err
	}
	if d.pi, err = harnessInstalled(piTrustRel, home); err != nil {
		return d, err
	}
	if d.agy {
		d.names = append(d.names, "agy")
	}
	if d.copilot {
		d.names = append(d.names, "copilot")
	}
	if d.pi {
		d.names = append(d.names, "pi")
	}
	return d, nil
}

func writeNoHarnesses(s *app.State, skipped []string, opts Options, color bool) error {
	if opts.AsJSON {
		var shownSkipped []string
		if !opts.Quiet {
			shownSkipped = skipped
		}
		if err := report.WriteJSON(s.Stdout, trustJSONReport{
			Mode:      trustMode(opts),
			Passed:    !opts.Check,
			Harnesses: []string{},
			Folders:   []folderReport{},
			Skipped:   shownSkipped,
		}); err != nil {
			return err
		}
	} else if _, err := io.WriteString(s.Stdout, report.Style("○ No agent harness state found; nothing to trust yet.", "dim", color)+"\n"); err != nil {
		return err
	}
	if opts.Check {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

func writeTrustApplyJSON(w io.Writer, harnesses []string, folderReports []folderReport, projects, skipped []string, opts Options) error {
	shown := make([]folderReport, 0, len(folderReports))
	for _, fr := range folderReports {
		if opts.Quiet && fr.Status == "already_trusted" {
			continue
		}
		shown = append(shown, fr)
	}
	var shownSkipped []string
	if !opts.Quiet {
		shownSkipped = skipped
	}
	return report.WriteJSON(w, trustJSONReport{
		Mode:      trustMode(opts),
		Passed:    true,
		Harnesses: harnesses,
		Folders:   shown,
		Projects:  projects,
		Skipped:   shownSkipped,
	})
}

func applyHarnessTrust(home string, folders, agyProjects []string, d detectedHarnesses, write bool) (map[string]map[string]struct{}, []string, error) {
	addedByHarness := make(map[string]map[string]struct{})
	if d.agy {
		changed, err := syncTrustedList(filepath.Join(home, agySettingsRel), "trustedWorkspaces", folders, home, false, write)
		if err != nil {
			return nil, nil, err
		}
		addedByHarness["agy"] = toSet(changed)
	}
	if d.copilot {
		changed, err := syncTrustedList(filepath.Join(home, copilotConfigRel), "trustedFolders", folders, home, true, write)
		if err != nil {
			return nil, nil, err
		}
		addedByHarness["copilot"] = toSet(changed)
	}
	if d.pi {
		changed, err := syncPiTrust(filepath.Join(home, piTrustRel), folders, home, write)
		if err != nil {
			return nil, nil, err
		}
		addedByHarness["pi"] = toSet(changed)
	}
	var projects []string
	if d.agy {
		var err error
		projects, err = registerAgyProjects(folders, agyProjects, home, write)
		if err != nil {
			return nil, nil, err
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

func printTrustReport(w io.Writer, folderReports []folderReport, projects, skipped []string, opts Options, color bool) error {
	verb := "trusted in "
	if opts.DryRun {
		verb = "would trust in "
	}
	for _, fr := range folderReports {
		if opts.Quiet && fr.Status == "already_trusted" {
			continue
		}
		var line string
		if len(fr.Harnesses) > 0 {
			line = report.Style("+", "pass", color) + " " + report.Style(fr.Path, "bold", color) + ": " + verb + strings.Join(fr.Harnesses, ", ") + "\n"
		} else {
			line = report.Style("✓", "dim", color) + " " + report.Style(fr.Path, "bold", color) + ": " + report.Style("already trusted", "dim", color) + "\n"
		}
		if _, err := io.WriteString(w, line); err != nil {
			return err
		}
	}
	projVerb := "added to agy Remote Control projects"
	if opts.DryRun {
		projVerb = "would add to agy Remote Control projects"
	}
	for _, p := range projects {
		if _, err := io.WriteString(w, report.Style("+", "pass", color)+" "+report.Style(p, "bold", color)+": "+projVerb+"\n"); err != nil {
			return err
		}
	}
	if !opts.Quiet {
		for _, sk := range skipped {
			if _, err := io.WriteString(w, report.Style("-", "warn", color)+" "+sk+": "+report.Style("skipped (origin is not a github.com repository of trust.github_owners)", "dim", color)+"\n"); err != nil {
				return err
			}
		}
	}
	return nil
}

func loadMissingHarnessMap(home string, folders []string, d detectedHarnesses) (map[string]map[string]struct{}, error) {
	missingMap := make(map[string]map[string]struct{})
	var err error
	if d.agy {
		var missing []string
		missing, err = syncTrustedList(filepath.Join(home, agySettingsRel), "trustedWorkspaces", folders, home, false, false)
		if err != nil {
			return nil, err
		}
		missingMap["agy"] = toSet(missing)
	}
	if d.copilot {
		var missing []string
		missing, err = syncTrustedList(filepath.Join(home, copilotConfigRel), "trustedFolders", folders, home, true, false)
		if err != nil {
			return nil, err
		}
		missingMap["copilot"] = toSet(missing)
	}
	if d.pi {
		var missing []string
		missing, err = syncPiTrust(filepath.Join(home, piTrustRel), folders, home, false)
		if err != nil {
			return nil, err
		}
		missingMap["pi"] = toSet(missing)
	}
	return missingMap, nil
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

func writeTrustCheckText(s *app.State, harnesses []string, shown []folderReport, missingProjects []string) error {
	color := s.UseColor(s.Stdout)
	for _, fr := range shown {
		var line string
		if fr.Status == "missing" {
			line = report.Style("-", "warn", color) + " " + report.Style(fr.Path, "bold", color) + ": not trusted in " + strings.Join(fr.Missing, ", ") + "\n"
		} else {
			line = report.Style("✓", "pass", color) + " " + report.Style(fr.Path, "bold", color) + ": trusted in " + strings.Join(harnesses, ", ") + "\n"
		}
		if _, err := io.WriteString(s.Stdout, line); err != nil {
			return err
		}
	}
	for _, p := range missingProjects {
		line := report.Style("-", "warn", color) + " " + report.Style(p, "bold", color) + ": not registered in agy Remote Control projects\n"
		if _, err := io.WriteString(s.Stdout, line); err != nil {
			return err
		}
	}
	return nil
}

func runCheck(s *app.State, folders, agyProjects []string, d detectedHarnesses, home string, opts Options) error {
	missingMap, err := loadMissingHarnessMap(home, folders, d)
	if err != nil {
		return err
	}
	var missingProjects []string
	if d.agy {
		missingProjects, err = registerAgyProjects(folders, agyProjects, home, false)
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
	} else if err := writeTrustCheckText(s, d.names, shown, missingProjects); err != nil {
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
