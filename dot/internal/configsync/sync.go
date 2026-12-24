package configsync

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
)

// Result records evaluating or applying one config spec, shell block, or skill symlink.
type Result struct {
	Spec   string `json:"spec"`
	Target string `json:"target"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
	Diff   string `json:"-"`
}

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
	Diff   bool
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
	return fsx.EvalReal(abs), nil
}

func syncJSONSpecs(configDir, resolvedHome, activeOS string, write, wantDiff bool) ([]Result, error) {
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
		res, err := syncOneSpec(sp, resolvedHome, activeOS, write, wantDiff)
		if err != nil {
			return nil, err
		}
		results = append(results, res)
	}
	return results, nil
}

func syncShellSpecFile(configDir, resolvedHome, activeOS string, write, wantDiff bool) ([]Result, error) {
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
		res, err := syncOneShellEntry(shellSpec, se, resolvedHome, activeOS, write, wantDiff)
		if err != nil {
			return nil, err
		}
		results = append(results, res)
	}
	return results, nil
}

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
	info, err := os.Stat(configDir)
	if err != nil || !info.IsDir() {
		return nil, errors.New("config specs directory not found: " + configDir)
	}
	results, err := syncJSONSpecs(configDir, resolvedHome, activeOS, opts.Write, opts.Diff)
	if err != nil {
		return nil, err
	}
	shellRes, err := syncShellSpecFile(configDir, resolvedHome, activeOS, opts.Write, opts.Diff)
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
	return results, nil
}

func writeSyncOutput(s *cli.State, results []Result, home string, opts Options, changed bool) error {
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
	return writeSyncText(s.Stdout, results, home, opts, report.UseColor(s.Stdout, s.NoColor))
}

// Run executes `dot sync` and prints text, diff, or JSON output.
func Run(ctx context.Context, s *cli.State, opts Options) error {
	if opts.Diff && opts.Quiet {
		return errs.NewUsage("--diff cannot be combined with --quiet")
	}
	if opts.Diff && opts.AsJSON {
		return errs.NewUsage("--diff cannot be combined with --json")
	}
	home, err := s.ResolveHome()
	if err != nil {
		return err
	}
	rawSource := opts.Source
	if rawSource == "" {
		rawSource = defaultSource(home)
	}
	source, err := resolveAbsReal(config.ExpandPath(rawSource, home))
	if err != nil {
		if opts.Source != "" {
			return errs.NewUsage(fmt.Sprintf("invalid --source path %s: %v", rawSource, err))
		}
		return fmt.Errorf("invalid CHEZMOI_SOURCE_DIR %s: %w", rawSource, err)
	}
	results, err := SyncConfigs(ctx, ConfigsOptions{
		Source: source,
		Home:   home,
		Write:  !opts.Diff && !opts.Check,
		Diff:   opts.Diff,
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
	if opts.Check {
		verb = "would update"
	}
	for _, r := range results {
		if opts.Quiet && r.Status != "changed" {
			continue
		}
		shown := report.DisplayPathInHome(r.Target, home)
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
