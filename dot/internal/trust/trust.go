package trust

import (
	"context"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/state"
)

// Schema is the versioned JSON schema identifier for `dot trust --json`.
const Schema = "dot.trust/v1"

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
	Schema    string         `json:"schema"`
	Mode      string         `json:"mode"`
	Passed    bool           `json:"passed"`
	Harnesses []string       `json:"harnesses"`
	Folders   []folderReport `json:"folders"`
	Skipped   []string       `json:"skipped"`
	Projects  []string       `json:"projects,omitempty"`
}

// Run registers or verifies folder trust and Antigravity projects across installed harnesses.
func Run(ctx context.Context, s *state.State, opts Options) error {
	targets := opts.Targets
	if len(targets) == 0 {
		targets = []string{"."}
	}
	if opts.Check && opts.DryRun {
		return errs.NewUsage("cannot combine --check with --dry-run")
	}
	if opts.Check && slices.Contains(targets, "all") {
		return errs.NewUsage("cannot combine --check with 'all'")
	}
	cfg, err := s.Config()
	if err != nil {
		return err
	}
	home := fsx.EvalReal(s.HomeDir())
	folders, skipped, err := collectTrustTargets(ctx, s, targets, home, forbiddenSet(home), cfg.Trust.GitHubOwners)
	if err != nil {
		return err
	}
	harnesses, hasAgy, hasCopilot, hasPi, err := detectHarnesses(home)
	if err != nil {
		return err
	}
	color := report.UseColor(s.Stdout, s.NoColor)
	if len(harnesses) == 0 {
		return writeNoHarnesses(s, opts, skipped, color)
	}
	if opts.Check {
		return runCheck(s, folders, skipped, harnesses, hasAgy, hasCopilot, hasPi, home, opts)
	}
	addedByHarness, projects, err := applyHarnessTrust(home, folders, cfg.Trust.AgyProjects, hasAgy, hasCopilot, hasPi, !opts.DryRun)
	if err != nil {
		return err
	}
	folderReports := buildFolderReports(folders, harnesses, addedByHarness, opts.DryRun)
	if opts.AsJSON {
		return writeTrustJSON(s.Stdout, opts, harnesses, folderReports, skipped, projects)
	}
	printTrustReport(s.Stdout, folderReports, projects, skipped, opts, color)
	return nil
}

func collectTrustTargets(ctx context.Context, s *state.State, targets []string, home string, forbidden map[string]struct{}, owners []string) (folders, skipped []string, err error) {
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
			return nil, nil, errs.New(errs.CodeRuntime, "refusing to trust "+f+": it contains the home directory")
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

func detectHarnesses(home string) (harnesses []string, hasAgy, hasCopilot, hasPi bool, err error) {
	hasAgy, err = harnessInstalled(agySettingsRel, home)
	if err != nil {
		return nil, false, false, false, err
	}
	hasCopilot, err = harnessInstalled(copilotConfigRel, home)
	if err != nil {
		return nil, false, false, false, err
	}
	hasPi, err = harnessInstalled(piTrustRel, home)
	if err != nil {
		return nil, false, false, false, err
	}
	if hasAgy {
		harnesses = append(harnesses, "agy")
	}
	if hasCopilot {
		harnesses = append(harnesses, "copilot")
	}
	if hasPi {
		harnesses = append(harnesses, "pi")
	}
	return harnesses, hasAgy, hasCopilot, hasPi, nil
}

func writeNoHarnesses(s *state.State, opts Options, skipped []string, color bool) error {
	if opts.AsJSON {
		if err := report.WriteJSON(s.Stdout, trustJSONReport{
			Schema:    Schema,
			Mode:      modeName(opts),
			Passed:    !opts.Check,
			Harnesses: []string{},
			Folders:   []folderReport{},
			Skipped:   skipped,
		}); err != nil {
			return err
		}
	} else {
		_, _ = io.WriteString(s.Stdout, report.Style("○ No agent harness state found; nothing to trust yet.", "dim", color)+"\n")
	}
	if opts.Check {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

func applyHarnessTrust(home string, folders, agyProjects []string, hasAgy, hasCopilot, hasPi, write bool) (map[string]map[string]struct{}, []string, error) {
	addedByHarness := make(map[string]map[string]struct{})
	if hasAgy {
		changed, err := updateTrustedList(filepath.Join(home, agySettingsRel), "trustedWorkspaces", folders, home, false, write)
		if err != nil {
			return nil, nil, err
		}
		addedByHarness["agy"] = toSet(changed)
	}
	if hasCopilot {
		changed, err := updateTrustedList(filepath.Join(home, copilotConfigRel), "trustedFolders", folders, home, true, write)
		if err != nil {
			return nil, nil, err
		}
		addedByHarness["copilot"] = toSet(changed)
	}
	if hasPi {
		changed, err := updatePiTrust(filepath.Join(home, piTrustRel), folders, home, write)
		if err != nil {
			return nil, nil, err
		}
		addedByHarness["pi"] = toSet(changed)
	}
	var projects []string
	if hasAgy {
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

func writeTrustJSON(w io.Writer, opts Options, harnesses []string, folderReports []folderReport, skipped, projects []string) error {
	shown := folderReports
	if opts.Quiet {
		shown = make([]folderReport, 0)
		for _, fr := range folderReports {
			if fr.Status != "already_trusted" {
				shown = append(shown, fr)
			}
		}
	}
	return report.WriteJSON(w, trustJSONReport{
		Schema:    Schema,
		Mode:      modeName(opts),
		Passed:    true,
		Harnesses: harnesses,
		Folders:   shown,
		Skipped:   skipped,
		Projects:  projects,
	})
}

func printTrustReport(w io.Writer, folderReports []folderReport, projects, skipped []string, opts Options, color bool) {
	verb := "trusted in "
	if opts.DryRun {
		verb = "would trust in "
	}
	for _, fr := range folderReports {
		if opts.Quiet && fr.Status == "already_trusted" {
			continue
		}
		if len(fr.Harnesses) > 0 {
			_, _ = io.WriteString(w, report.Style("+", "pass", color)+" "+report.Style(fr.Path, "bold", color)+": "+verb+strings.Join(fr.Harnesses, ", ")+"\n")
		} else {
			_, _ = io.WriteString(w, report.Style("✓", "dim", color)+" "+report.Style(fr.Path, "bold", color)+": "+report.Style("already trusted", "dim", color)+"\n")
		}
	}
	projVerb := "added to agy Remote Control projects"
	if opts.DryRun {
		projVerb = "would add to agy Remote Control projects"
	}
	for _, p := range projects {
		_, _ = io.WriteString(w, report.Style("+", "pass", color)+" "+report.Style(p, "bold", color)+": "+projVerb+"\n")
	}
	if !opts.Quiet {
		for _, sk := range skipped {
			_, _ = io.WriteString(w, report.Style("-", "warn", color)+" "+sk+": "+report.Style("skipped (origin is not a github.com repository of trust.github_owners)", "dim", color)+"\n")
		}
	}
}

func loadTrustedHarnessMap(home string, folders []string, hasAgy, hasCopilot, hasPi bool) (map[string]map[string]struct{}, error) {
	trustedMap := make(map[string]map[string]struct{})
	var err error
	if hasAgy {
		trustedMap["agy"], err = checkTrustedList(filepath.Join(home, agySettingsRel), "trustedWorkspaces", folders, false)
		if err != nil {
			return nil, err
		}
	}
	if hasCopilot {
		trustedMap["copilot"], err = checkTrustedList(filepath.Join(home, copilotConfigRel), "trustedFolders", folders, true)
		if err != nil {
			return nil, err
		}
	}
	if hasPi {
		trustedMap["pi"], err = checkPiTrust(filepath.Join(home, piTrustRel), folders)
		if err != nil {
			return nil, err
		}
	}
	return trustedMap, nil
}

func buildTrustReports(folders, harnesses []string, trustedMap map[string]map[string]struct{}, quiet bool) (shown []folderReport, allOK bool) {
	allOK = true
	shown = make([]folderReport, 0, len(folders))
	for _, f := range folders {
		var missing []string
		for _, h := range harnesses {
			if _, ok := trustedMap[h][f]; !ok {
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

func writeTrustCheckText(s *state.State, harnesses []string, shown []folderReport) {
	color := report.UseColor(s.Stdout, s.NoColor)
	for _, fr := range shown {
		if fr.Status == "missing" {
			_, _ = io.WriteString(s.Stdout, report.Style("-", "warn", color)+" "+report.Style(fr.Path, "bold", color)+": not trusted in "+strings.Join(fr.Missing, ", ")+"\n")
		} else {
			_, _ = io.WriteString(s.Stdout, report.Style("✓", "pass", color)+" "+report.Style(fr.Path, "bold", color)+": trusted in "+strings.Join(harnesses, ", ")+"\n")
		}
	}
}

func runCheck(s *state.State, folders, skipped, harnesses []string, hasAgy, hasCopilot, hasPi bool, home string, opts Options) error {
	trustedMap, err := loadTrustedHarnessMap(home, folders, hasAgy, hasCopilot, hasPi)
	if err != nil {
		return err
	}
	shown, allOK := buildTrustReports(folders, harnesses, trustedMap, opts.Quiet)
	if opts.AsJSON {
		if err := report.WriteJSON(s.Stdout, trustJSONReport{
			Schema:    Schema,
			Mode:      "check",
			Passed:    allOK,
			Harnesses: harnesses,
			Folders:   shown,
			Skipped:   skipped,
		}); err != nil {
			return err
		}
	} else {
		writeTrustCheckText(s, harnesses, shown)
	}
	if !allOK {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

func modeName(opts Options) string {
	if opts.Check {
		return "check"
	}
	if opts.DryRun {
		return "dry_run"
	}
	return "apply"
}

func toSet(items []string) map[string]struct{} {
	out := make(map[string]struct{}, len(items))
	for _, i := range items {
		out[i] = struct{}{}
	}
	return out
}
