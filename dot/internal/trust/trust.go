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
	forbidden := forbiddenSet(home)
	selected := make(map[string]struct{})
	excluded := make(map[string]struct{})
	for _, t := range targets {
		found, skipped, err := targetFolders(ctx, s, t, home, forbidden, cfg.Trust.GitHubOwners)
		if err != nil {
			return err
		}
		for _, f := range found {
			selected[f] = struct{}{}
		}
		for _, sk := range skipped {
			excluded[sk] = struct{}{}
		}
	}
	folders := make([]string, 0, len(selected))
	for f := range selected {
		if _, bad := forbidden[f]; bad {
			return errs.New(errs.CodeRuntime, "refusing to trust "+f+": it contains the home directory")
		}
		folders = append(folders, f)
	}
	slices.Sort(folders)
	skipped := make([]string, 0)
	for sk := range excluded {
		if _, ok := selected[sk]; !ok {
			skipped = append(skipped, sk)
		}
	}
	slices.Sort(skipped)

	hasAgy, err := harnessInstalled(agySettingsRel, home)
	if err != nil {
		return err
	}
	hasCopilot, err := harnessInstalled(copilotConfigRel, home)
	if err != nil {
		return err
	}
	hasPi, err := harnessInstalled(piTrustRel, home)
	if err != nil {
		return err
	}
	var harnesses []string
	if hasAgy {
		harnesses = append(harnesses, "agy")
	}
	if hasCopilot {
		harnesses = append(harnesses, "copilot")
	}
	if hasPi {
		harnesses = append(harnesses, "pi")
	}
	color := report.UseColor(s.Stdout, s.NoColor)
	if len(harnesses) == 0 {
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

	if opts.Check {
		return runCheck(s, folders, skipped, harnesses, hasAgy, hasCopilot, hasPi, home, opts)
	}
	write := !opts.DryRun
	addedByHarness := make(map[string]map[string]struct{})
	if hasAgy {
		changed, err := updateTrustedList(filepath.Join(home, agySettingsRel), "trustedWorkspaces", folders, home, false, write)
		if err != nil {
			return err
		}
		addedByHarness["agy"] = toSet(changed)
	}
	if hasCopilot {
		changed, err := updateTrustedList(filepath.Join(home, copilotConfigRel), "trustedFolders", folders, home, true, write)
		if err != nil {
			return err
		}
		addedByHarness["copilot"] = toSet(changed)
	}
	if hasPi {
		changed, err := updatePiTrust(filepath.Join(home, piTrustRel), folders, home, write)
		if err != nil {
			return err
		}
		addedByHarness["pi"] = toSet(changed)
	}
	var projects []string
	if hasAgy {
		projects, err = registerAgyProjects(folders, cfg.Trust.AgyProjects, home, write)
		if err != nil {
			return err
		}
	}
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
			if opts.DryRun {
				st = "would_trust"
			}
		}
		folderReports = append(folderReports, folderReport{Path: f, Status: st, Harnesses: added})
	}
	if opts.AsJSON {
		shown := folderReports
		if opts.Quiet {
			shown = make([]folderReport, 0)
			for _, fr := range folderReports {
				if fr.Status != "already_trusted" {
					shown = append(shown, fr)
				}
			}
		}
		return report.WriteJSON(s.Stdout, trustJSONReport{
			Schema:    Schema,
			Mode:      modeName(opts),
			Passed:    true,
			Harnesses: harnesses,
			Folders:   shown,
			Skipped:   skipped,
			Projects:  projects,
		})
	}
	verb := "trusted in "
	if opts.DryRun {
		verb = "would trust in "
	}
	for _, fr := range folderReports {
		if opts.Quiet && fr.Status == "already_trusted" {
			continue
		}
		if len(fr.Harnesses) > 0 {
			_, _ = io.WriteString(s.Stdout, report.Style("+", "pass", color)+" "+report.Style(fr.Path, "bold", color)+": "+verb+strings.Join(fr.Harnesses, ", ")+"\n")
		} else {
			_, _ = io.WriteString(s.Stdout, report.Style("✓", "dim", color)+" "+report.Style(fr.Path, "bold", color)+": "+report.Style("already trusted", "dim", color)+"\n")
		}
	}
	projVerb := "added to agy Remote Control projects"
	if opts.DryRun {
		projVerb = "would add to agy Remote Control projects"
	}
	for _, p := range projects {
		_, _ = io.WriteString(s.Stdout, report.Style("+", "pass", color)+" "+report.Style(p, "bold", color)+": "+projVerb+"\n")
	}
	if !opts.Quiet {
		for _, sk := range skipped {
			_, _ = io.WriteString(s.Stdout, report.Style("-", "warn", color)+" "+sk+": "+report.Style("skipped (origin is not a github.com repository of trust.github_owners)", "dim", color)+"\n")
		}
	}
	return nil
}

func runCheck(s *state.State, folders, skipped, harnesses []string, hasAgy, hasCopilot, hasPi bool, home string, opts Options) error {
	trustedMap := make(map[string]map[string]struct{})
	var err error
	if hasAgy {
		trustedMap["agy"], err = checkTrustedList(filepath.Join(home, agySettingsRel), "trustedWorkspaces", folders, false)
		if err != nil {
			return err
		}
	}
	if hasCopilot {
		trustedMap["copilot"], err = checkTrustedList(filepath.Join(home, copilotConfigRel), "trustedFolders", folders, true)
		if err != nil {
			return err
		}
	}
	if hasPi {
		trustedMap["pi"], err = checkPiTrust(filepath.Join(home, piTrustRel), folders)
		if err != nil {
			return err
		}
	}
	allOK := true
	folderReports := make([]folderReport, 0, len(folders))
	for _, f := range folders {
		var missing []string
		for _, h := range harnesses {
			if _, ok := trustedMap[h][f]; !ok {
				missing = append(missing, h)
			}
		}
		if len(missing) > 0 {
			allOK = false
			folderReports = append(folderReports, folderReport{Path: f, Status: "missing", Missing: missing})
		} else {
			folderReports = append(folderReports, folderReport{Path: f, Status: "trusted", Harnesses: harnesses})
		}
	}
	shown := folderReports
	if opts.Quiet {
		shown = make([]folderReport, 0)
		for _, fr := range folderReports {
			if fr.Status == "missing" {
				shown = append(shown, fr)
			}
		}
	}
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
		color := report.UseColor(s.Stdout, s.NoColor)
		for _, fr := range shown {
			if fr.Status == "missing" {
				_, _ = io.WriteString(s.Stdout, report.Style("-", "warn", color)+" "+report.Style(fr.Path, "bold", color)+": not trusted in "+strings.Join(fr.Missing, ", ")+"\n")
			} else {
				_, _ = io.WriteString(s.Stdout, report.Style("✓", "pass", color)+" "+report.Style(fr.Path, "bold", color)+": trusted in "+strings.Join(harnesses, ", ")+"\n")
			}
		}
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
