// Package configsync merges declarative JSON/JSONC configs, managed shell blocks, and skill symlinks.
package configsync

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
)

// Result records evaluating or applying one config spec, shell block, or skill symlink.
type Result struct {
	Spec          string `json:"spec"`
	Target        string `json:"target"`
	Status        string `json:"status"`
	Reason        string `json:"reason,omitempty"`
	Diff          string `json:"-"`
	SecurityFloor bool   `json:"-"`
}

// Options configures `dot sync`.
type Options struct {
	Source string
	Diff   bool
	Check  bool
	DryRun bool
	AsJSON bool
	Quiet  bool
}

// ConfigsOptions configures SyncConfigs directly for tests and internal callers.
type ConfigsOptions struct {
	Source string
	Home   string
	OSName string
	Write  bool
	Diff   bool
	Getenv func(string) string
}

func currentOS() string {
	if runtime.GOOS == "darwin" {
		return "darwin"
	}
	return "linux"
}

func isValidSyncSource(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "configs"))
	return err == nil && info.IsDir()
}

func resolveAbsReal(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	return fsx.EvalReal(abs), nil
}

func recordTarget(seen map[string]string, res Result) error {
	if res.Status == "skipped" {
		return nil
	}
	if prev, dup := seen[res.Target]; dup {
		return errors.New("duplicate target " + res.Target + " declared by " + prev + " and " + res.Spec)
	}
	seen[res.Target] = res.Spec
	return nil
}

func planJSONSpecs(configDir, resolvedHome, activeOS string, wantDiff bool, getenv func(string) string, seen map[string]string) ([]Result, []plannedWrite, error) {
	entries, err := os.ReadDir(configDir)
	if err != nil {
		return nil, nil, err
	}
	var specFiles []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			specFiles = append(specFiles, filepath.Join(configDir, e.Name()))
		}
	}
	slices.Sort(specFiles)
	results := make([]Result, 0, len(specFiles))
	var writes []plannedWrite
	for _, sp := range specFiles {
		res, pw, err := planOneSpec(sp, resolvedHome, activeOS, wantDiff, getenv)
		if err != nil {
			return nil, nil, err
		}
		if err := recordTarget(seen, res); err != nil {
			return nil, nil, err
		}
		results = append(results, res)
		if pw.writeContent || pw.repairMode {
			writes = append(writes, pw)
		}
	}
	return results, writes, nil
}

func planShellSpecFile(configDir, resolvedHome, activeOS string, wantDiff bool, seen map[string]string) ([]Result, []plannedWrite, error) {
	shellSpec := filepath.Join(configDir, "shell.yaml")
	_, exists, err := fsx.LstatRegular(shellSpec, "shell spec")
	if err != nil {
		return nil, nil, err
	}
	if !exists {
		return nil, nil, nil
	}
	shellEntries, err := LoadShellSpecs(shellSpec)
	if err != nil {
		return nil, nil, err
	}
	results := make([]Result, 0, len(shellEntries))
	var writes []plannedWrite
	for _, se := range shellEntries {
		res, pw, err := planOneShellEntry(shellSpec, se, resolvedHome, activeOS, wantDiff)
		if err != nil {
			return nil, nil, err
		}
		if err := recordTarget(seen, res); err != nil {
			return nil, nil, err
		}
		results = append(results, res)
		if pw.writeContent || pw.repairMode {
			writes = append(writes, pw)
		}
	}
	return results, writes, nil
}

func checkSkillsDir(skillsRoot string) (bool, error) {
	info, err := os.Lstat(skillsRoot)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return false, errors.New("refusing symlinked skills directory: " + skillsRoot)
	}
	if !info.IsDir() {
		return false, errors.New("skills path must be a directory: " + skillsRoot)
	}
	return true, nil
}

func missingConfigsErr(resolvedSource, configDir string) error {
	return app.SourceNotFoundError("config specs directory not found: "+configDir, resolvedSource, isValidSyncSource)
}

// SyncConfigs validates and plans all JSON/JSONC specs, shell blocks, and skill links before applying any write.
func SyncConfigs(ctx context.Context, opts ConfigsOptions) ([]Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	home, err := fsx.ResolveHome(opts.Home)
	if err != nil {
		return nil, err
	}
	resolvedHome, err := resolveAbsReal(home)
	if err != nil {
		return nil, err
	}
	resolvedSource, err := resolveAbsReal(opts.Source)
	if err != nil {
		return nil, err
	}
	activeOS := opts.OSName
	if activeOS == "" {
		activeOS = currentOS()
	}
	configDir := filepath.Join(resolvedSource, "configs")
	info, err := os.Lstat(configDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, missingConfigsErr(resolvedSource, configDir)
		}
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("refusing symlinked configs directory: " + configDir)
	}
	if !info.IsDir() {
		return nil, missingConfigsErr(resolvedSource, configDir)
	}

	// Phase 1: load, validate, and plan every target before touching disk.
	seenTargets := make(map[string]string)
	results, writes, err := planJSONSpecs(configDir, resolvedHome, activeOS, opts.Diff, opts.Getenv, seenTargets)
	if err != nil {
		return nil, err
	}
	shellRes, shellWrites, err := planShellSpecFile(configDir, resolvedHome, activeOS, opts.Diff, seenTargets)
	if err != nil {
		return nil, err
	}
	results = append(results, shellRes...)
	writes = append(writes, shellWrites...)

	hasSkills, err := checkSkillsDir(filepath.Join(resolvedSource, "skills"))
	if err != nil {
		return nil, err
	}
	var skillPlan plannedSkills
	if hasSkills {
		skillPlan, err = planSkillLinks(resolvedSource, resolvedHome)
		if err != nil {
			return nil, err
		}
		results = append(results, skillPlan.results...)
	}

	// Phase 2: apply only after every spec, shell entry, and skill link validates cleanly.
	if opts.Write {
		if err := applyPlannedSync(ctx, resolvedHome, writes, hasSkills, skillPlan); err != nil {
			return nil, err
		}
	}
	return results, nil
}

func applyPlannedSync(ctx context.Context, resolvedHome string, writes []plannedWrite, hasSkills bool, skillPlan plannedSkills) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, pw := range writes {
		if err := pw.apply(resolvedHome); err != nil {
			return err
		}
	}
	if !hasSkills {
		return nil
	}
	return applySkillChanges(resolvedHome, skillPlan)
}

func writeSyncOutput(s *app.State, results []Result, home string, opts Options, changed bool) error {
	if opts.AsJSON {
		shown := make([]Result, 0, len(results))
		for _, r := range results {
			if opts.Quiet && r.Status != "changed" {
				continue
			}
			shown = append(shown, r)
		}
		mode := "apply"
		if opts.Check {
			mode = "check"
		} else if opts.DryRun {
			mode = "dry_run"
		}
		return report.WriteJSON(s.Stdout, struct {
			Mode    string   `json:"mode"`
			Changed bool     `json:"changed"`
			Passed  bool     `json:"passed"`
			Results []Result `json:"results"`
		}{
			Mode:    mode,
			Changed: changed,
			Passed:  !opts.Check || !changed,
			Results: shown,
		})
	}
	if opts.Diff {
		for _, r := range results {
			if r.Diff == "" {
				continue
			}
			if _, err := io.WriteString(s.Stdout, r.Diff); err != nil {
				return err
			}
		}
		return nil
	}
	return writeSyncText(s.Stdout, results, home, opts, s.UseColor(s.Stdout))
}

// Run executes `dot sync` and prints text, diff, or JSON output.
func Run(ctx context.Context, s *app.State, opts Options) error {
	if opts.Diff && opts.Quiet {
		return errs.NewUsage("--diff cannot be combined with --quiet")
	}
	if opts.Diff && opts.AsJSON {
		return errs.NewUsage("--diff cannot be combined with --json")
	}
	if opts.Diff && opts.DryRun {
		return errs.NewUsage("--diff cannot be combined with --dry-run")
	}
	if opts.Check && opts.DryRun {
		return errs.NewUsage("--check cannot be combined with --dry-run")
	}
	home, err := s.ResolveHome()
	if err != nil {
		return err
	}
	source, err := s.ResolveChezmoiSource(ctx, opts.Source, isValidSyncSource)
	if err != nil {
		if opts.Source != "" {
			return errs.NewUsage("invalid --source path " + opts.Source + ": " + err.Error())
		}
		return err
	}
	results, err := SyncConfigs(ctx, ConfigsOptions{
		Source: source,
		Home:   home,
		Write:  !opts.Diff && !opts.Check && !opts.DryRun,
		Diff:   opts.Diff,
		Getenv: s.Getenv,
	})
	if err != nil {
		return err
	}
	changed := slices.ContainsFunc(results, func(r Result) bool { return r.Status == "changed" })
	if err := writeSyncOutput(s, results, home, opts, changed); err != nil {
		return err
	}
	if opts.Check && changed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

func writeSyncText(w io.Writer, results []Result, home string, opts Options, color bool) error {
	verb := "updated"
	if opts.Check || opts.DryRun {
		verb = "would update"
	}
	for _, r := range results {
		if opts.Quiet && r.Status != "changed" {
			continue
		}
		shown := report.SanitizeText(report.DisplayPathInHome(r.Target, home))
		reason := report.SanitizeText(r.Reason)
		var line string
		switch r.Status {
		case "changed":
			detail := verb
			if reason != "" {
				detail = verb + " (" + reason + ")"
			}
			line = report.Style("+", "pass", color) + " " + report.Style(shown, "bold", color) + ": " + detail + "\n"
		case "skipped":
			note := "skipped"
			if reason != "" {
				note = "skipped (" + reason + ")"
			}
			line = report.Style("○", "dim", color) + " " + shown + ": " + report.Style(note, "dim", color) + "\n"
		default:
			line = report.Style("✓", "dim", color) + " " + shown + ": " + report.Style("ok", "dim", color) + "\n"
		}
		if _, err := io.WriteString(w, line); err != nil {
			return err
		}
	}
	return nil
}
