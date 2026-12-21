package sync

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/state"
)

// Schema is the versioned JSON schema identifier for `dot sync --json`.
const Schema = "dot.sync/v1"

// Options configures `dot sync`.
type Options struct {
	Source string
	Diff   bool
	Check  bool
	AsJSON bool
	Quiet  bool
}

// ConfigsOptions configures SyncConfigs directly for tests and internal callers.
type ConfigsOptions struct {
	Source string
	Home   string
	OSName string
	Write  bool
	Stderr io.Writer
	Runner runner.Runner
}

type syncJSONReport struct {
	Schema  string   `json:"schema"`
	Source  string   `json:"source"`
	Changed bool     `json:"changed"`
	Results []Result `json:"results"`
}

func currentOS() string {
	if runtime.GOOS == "darwin" {
		return "darwin"
	}
	return "linux"
}

func defaultSource(home string) string {
	if raw := strings.TrimSpace(os.Getenv("CHEZMOI_SOURCE_DIR")); raw != "" {
		return config.ExpandPath(raw, home)
	}
	return filepath.Join(home, ".local", "share", "chezmoi")
}

func resolveAbsReal(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if res, err := filepath.EvalSymlinks(abs); err == nil {
		return res, nil
	}
	return abs, nil
}

func syncJSONSpecs(configDir, resolvedHome, activeOS string, write bool) ([]Result, error) {
	entries, err := os.ReadDir(configDir)
	if err != nil {
		return nil, err
	}
	var specFiles []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			specFiles = append(specFiles, filepath.Join(configDir, e.Name()))
		}
	}
	slices.Sort(specFiles)
	results := make([]Result, 0, len(specFiles))
	for _, sp := range specFiles {
		res, err := syncOneSpec(sp, resolvedHome, activeOS, write)
		if err != nil {
			return nil, err
		}
		results = append(results, res)
	}
	return results, nil
}

func syncShellSpecFile(configDir, resolvedHome, activeOS string, write bool) ([]Result, error) {
	shellSpec := filepath.Join(configDir, "shell.yaml")
	si, err := os.Stat(shellSpec)
	if err != nil || !si.Mode().IsRegular() {
		return nil, nil //nolint:nilerr // shell.yaml is optional
	}
	shellEntries, err := loadShellSpecs(shellSpec)
	if err != nil {
		return nil, err
	}
	results := make([]Result, 0, len(shellEntries))
	for _, se := range shellEntries {
		res, err := syncOneShellEntry(shellSpec, se, resolvedHome, activeOS, write)
		if err != nil {
			return nil, err
		}
		results = append(results, res)
	}
	return results, nil
}

func shouldSyncHooks(resolvedSource, resolvedHome string) bool {
	di, err := os.Stat(filepath.Join(resolvedSource, "dot_agents"))
	if err != nil || !di.IsDir() {
		return false
	}
	realHome, _ := os.UserHomeDir()
	realHomeResolved, _ := resolveAbsReal(realHome)
	defSource, _ := resolveAbsReal(defaultSource(resolvedHome))
	return resolvedHome != realHomeResolved || resolvedSource == defSource
}

// SyncConfigs evaluates or applies every config spec, shell block spec, skill symlink, and hook under source.
func SyncConfigs(ctx context.Context, opts ConfigsOptions) ([]Result, error) {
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
	info, err := os.Stat(configDir)
	if err != nil || !info.IsDir() {
		return nil, errs.New(errs.CodeRuntime, "config specs directory not found: "+configDir)
	}
	results, err := syncJSONSpecs(configDir, resolvedHome, activeOS, opts.Write)
	if err != nil {
		return nil, err
	}
	shellRes, err := syncShellSpecFile(configDir, resolvedHome, activeOS, opts.Write)
	if err != nil {
		return nil, err
	}
	results = append(results, shellRes...)
	if si, err := os.Stat(filepath.Join(resolvedSource, "skills")); err == nil && si.IsDir() {
		linkRes, err := syncSkillLinks(resolvedSource, resolvedHome, opts.Write)
		if err != nil {
			return nil, err
		}
		results = append(results, linkRes...)
	}
	if shouldSyncHooks(resolvedSource, resolvedHome) {
		hookRes, err := SyncWorkstationHooks(ctx, HooksOptions{
			Source: resolvedSource,
			Home:   resolvedHome,
			OSName: activeOS,
			Write:  opts.Write,
			Stderr: opts.Stderr,
			Runner: opts.Runner,
		})
		if err != nil {
			return nil, err
		}
		results = append(results, hookRes...)
	}
	return results, nil
}

// Run executes `dot sync` and prints text, diff, or JSON output.
func Run(ctx context.Context, s *state.State, opts Options) error {
	if opts.Diff && (opts.AsJSON || opts.Quiet) {
		return errs.NewUsage("--diff cannot be combined with --json or --quiet")
	}
	home := s.HomeDir()
	rawSource := opts.Source
	if rawSource == "" {
		rawSource = defaultSource(home)
	}
	source, err := resolveAbsReal(config.ExpandPath(rawSource, home))
	if err != nil {
		if opts.Source != "" {
			return errs.NewUsage(fmt.Sprintf("invalid --source path %s: %v", rawSource, err))
		}
		return errs.New(errs.CodeRuntime, fmt.Sprintf("invalid CHEZMOI_SOURCE_DIR %s: %v", rawSource, err))
	}
	write := !opts.Diff && !opts.Check
	results, err := SyncConfigs(ctx, ConfigsOptions{
		Source: source,
		Home:   home,
		Write:  write,
		Stderr: s.Stderr,
		Runner: s.Runner,
	})
	if err != nil {
		return err
	}
	changed := false
	for _, r := range results {
		if r.Status == "changed" {
			changed = true
			break
		}
	}
	switch {
	case opts.AsJSON:
		if err := writeSyncJSON(s.Stdout, source, changed, results, opts.Quiet); err != nil {
			return err
		}
	case opts.Diff:
		for _, r := range results {
			if r.Diff != "" {
				if _, err := io.WriteString(s.Stdout, r.Diff); err != nil {
					return err
				}
			}
		}
	default:
		if err := writeSyncText(s.Stdout, results, opts, report.UseColor(s.Stdout, s.NoColor)); err != nil {
			return err
		}
	}
	if opts.Check && changed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

func writeSyncJSON(w io.Writer, source string, changed bool, results []Result, quiet bool) error {
	shown := results
	if quiet {
		shown = make([]Result, 0)
		for _, r := range results {
			if r.Status == "changed" {
				shown = append(shown, r)
			}
		}
	}
	if shown == nil {
		shown = []Result{}
	}
	return report.WriteJSON(w, syncJSONReport{
		Schema:  Schema,
		Source:  source,
		Changed: changed,
		Results: shown,
	})
}

func writeSyncText(w io.Writer, results []Result, opts Options, color bool) error {
	verb := "updated"
	if opts.Check {
		verb = "would update"
	}
	for _, r := range results {
		if opts.Quiet && r.Status != "changed" {
			continue
		}
		shown := report.DisplayPath(r.Target)
		var line string
		switch r.Status {
		case "changed":
			detail := verb
			if r.Reason != "" {
				detail = verb + " (" + r.Reason + ")"
			}
			line = report.Style("+", "pass", color) + " " + report.Style(shown, "bold", color) + ": " + detail + "\n"
		case "skipped":
			note := "skipped"
			if r.Reason != "" {
				note = "skipped (" + r.Reason + ")"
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
