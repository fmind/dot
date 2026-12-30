package config

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
)

// StarterYAML is the annotated default configuration written by `dot config init`,
// derived directly from Default() so defaults have one owner.
var StarterYAML = buildStarterYAML(Default())

func formatYAMLList(items []string, indent string) string {
	if len(items) == 0 {
		return " []"
	}
	var b strings.Builder
	for _, item := range items {
		b.WriteString("\n")
		b.WriteString(indent)
		b.WriteString("- ")
		b.WriteString(item)
	}
	return b.String()
}

func buildStarterYAML(cfg Config) string {
	return fmt.Sprintf(`# Local workstation configuration for dot (~/.config/dot.yaml).
# All keys are optional. Lists replace built-in defaults except auth.workspace.extra_scopes.
# Inspect effective settings with: dot config
# Validate this file and any dot.*.yaml profiles with: dot config --check

auth:
  login:%s
  workspace:
    extra_scopes:%s

pull:
  directories:%s

trust:
  github_owners:%s
  agy_projects:%s

privacy:
  allowed_tokens:%s
  deny_tokens:%s
  allowed_email_domains:%s

review:
  harness: %s
  model: %s
  effort: %s
  timeout: %s
`,
		formatYAMLList(cfg.Auth.Login, "    "),
		formatYAMLList(cfg.Auth.Workspace.ExtraScopes, "      "),
		formatYAMLList(cfg.Pull.Directories, "    "),
		formatYAMLList(cfg.Trust.GitHubOwners, "    "),
		formatYAMLList(cfg.Trust.AgyProjects, "    "),
		formatYAMLList(cfg.Privacy.AllowedTokens, "    "),
		formatYAMLList(cfg.Privacy.DenyTokens, "    "),
		formatYAMLList(cfg.Privacy.AllowedEmailDomains, "    "),
		cfg.Review.Harness,
		cfg.Review.Model,
		cfg.Review.Effort,
		cfg.Review.Timeout,
	)
}

// CheckOptions configures `dot config --check`.
type CheckOptions struct {
	Home      string
	ConfigArg string
	Explicit  bool
	Stdout    io.Writer
	ColorMode report.ColorMode
	AsJSON    bool
	Quiet     bool
}

// CheckFileResult records the validation status of one config file or defaults fallback.
type CheckFileResult struct {
	Path   string `json:"path"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

// InitOptions configures `dot config init`.
type InitOptions struct {
	Home      string
	ConfigArg string
	Stdout    io.Writer
	ColorMode report.ColorMode
	DryRun    bool
	Force     bool
	AsJSON    bool
}

// DiscoverProfilePaths returns sorted ~/.config/dot.<name>.yaml profile paths under home.
func DiscoverProfilePaths(home string) ([]string, error) {
	cfgDir := filepath.Join(home, ".config")
	entries, err := os.ReadDir(cfgDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read %s: %w", cfgDir, err)
	}
	var out []string
	for _, de := range entries {
		if de.IsDir() {
			continue
		}
		name := de.Name()
		if strings.HasPrefix(name, "dot.") && strings.HasSuffix(name, ".yaml") && len(name) > len("dot..yaml") {
			out = append(out, filepath.Join(cfgDir, name))
		}
	}
	return out, nil
}

func checkOneConfig(arg, home string) CheckFileResult {
	res, err := LoadInHome(arg, home)
	if err != nil {
		path, _, perr := filePathInHome(arg, home)
		if perr != nil {
			path = arg
		}
		return CheckFileResult{Path: path, Status: "error", Error: err.Error()}
	}
	if !res.Exists {
		return CheckFileResult{Path: res.Path, Status: "defaults"}
	}
	return CheckFileResult{Path: res.Path, Status: "ok"}
}

// RunCheck validates either one explicit config path or the default dot.yaml plus all dot.*.yaml profiles.
func RunCheck(opts CheckOptions) error {
	var results []CheckFileResult
	if opts.Explicit || opts.ConfigArg != "" {
		results = []CheckFileResult{checkOneConfig(opts.ConfigArg, opts.Home)}
	} else {
		results = append(results, checkOneConfig("", opts.Home))
		profiles, err := DiscoverProfilePaths(opts.Home)
		if err != nil {
			return err
		}
		for _, p := range profiles {
			results = append(results, checkOneConfig(p, opts.Home))
		}
	}
	passed := true
	shown := make([]CheckFileResult, 0, len(results))
	for _, r := range results {
		if r.Status == "error" {
			passed = false
		}
		if !opts.Quiet || r.Status == "error" {
			shown = append(shown, r)
		}
	}
	if opts.AsJSON {
		if err := report.WriteJSON(opts.Stdout, struct {
			Mode   string            `json:"mode"`
			Passed bool              `json:"passed"`
			Files  []CheckFileResult `json:"files"`
		}{
			Mode:   "check",
			Passed: passed,
			Files:  shown,
		}); err != nil {
			return err
		}
	} else if err := writeCheckText(opts.Stdout, shown, opts.Home, opts.ColorMode); err != nil {
		return err
	}
	if !passed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

func writeCheckText(w io.Writer, shown []CheckFileResult, home string, colorMode report.ColorMode) error {
	color := report.UseColorMode(w, colorMode)
	for _, r := range shown {
		disp := report.SanitizeText(report.DisplayPathInHome(r.Path, home))
		var line string
		switch r.Status {
		case "error":
			line = report.Style("✗", "fail", color) + " " + report.Style(disp, "bold", color) + ": " + report.SanitizeText(r.Error) + "\n"
		case "defaults":
			line = report.Style("✓", "dim", color) + " built-in defaults (no " + disp + ")\n"
		default:
			line = report.Style("✓", "pass", color) + " " + report.Style(disp, "bold", color) + ": ok\n"
		}
		if _, err := io.WriteString(w, line); err != nil {
			return err
		}
	}
	return nil
}

// RunInit writes the annotated starter configuration file unless it already exists (without --force).
func RunInit(opts InitOptions) error {
	target, _, err := filePathInHome(opts.ConfigArg, opts.Home)
	if err != nil {
		return err
	}
	resolved, err := fsx.RejectSymlinkOutputPath(target)
	if err != nil {
		return err
	}
	parent := filepath.Dir(resolved)
	_, statErr := os.Lstat(resolved)
	existed := statErr == nil
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return fmt.Errorf("inspect %s: %w", resolved, statErr)
	}
	if existed && !opts.Force {
		return errs.NewConflict(
			"config file already exists: "+report.DisplayPathInHome(resolved, opts.Home),
			"Pass --force to overwrite or inspect with `dot config`.",
		)
	}
	if opts.DryRun {
		if opts.AsJSON {
			return report.WriteJSON(opts.Stdout, struct {
				Mode        string `json:"mode"`
				Path        string `json:"path"`
				Created     bool   `json:"created"`
				Overwritten bool   `json:"overwritten"`
				Content     string `json:"content"`
			}{
				Mode:    "dry_run",
				Path:    resolved,
				Content: StarterYAML,
			})
		}
		_, err := io.WriteString(opts.Stdout, StarterYAML)
		return err
	}
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", parent, err)
	}
	if opts.Force {
		if err := fsx.WriteAtomicFile(resolved, []byte(StarterYAML), 0o600); err != nil {
			return fmt.Errorf("write %s: %w", resolved, err)
		}
	} else if err := fsx.WriteAtomicFileExclusive(resolved, []byte(StarterYAML), 0o600); err != nil {
		if errors.Is(err, os.ErrExist) {
			return errs.NewConflict(
				"config file already exists: "+report.DisplayPathInHome(resolved, opts.Home),
				"Pass --force to overwrite or inspect with `dot config`.",
			)
		}
		return fmt.Errorf("write %s: %w", resolved, err)
	}
	if opts.AsJSON {
		return report.WriteJSON(opts.Stdout, struct {
			Mode        string `json:"mode"`
			Path        string `json:"path"`
			Created     bool   `json:"created"`
			Overwritten bool   `json:"overwritten"`
		}{
			Mode:        "apply",
			Path:        resolved,
			Created:     !existed,
			Overwritten: existed,
		})
	}
	verb := "created"
	if existed {
		verb = "overwritten"
	}
	color := report.UseColorMode(opts.Stdout, opts.ColorMode)
	disp := report.SanitizeText(report.DisplayPathInHome(resolved, opts.Home))
	_, err = fmt.Fprintf(opts.Stdout, "%s %s: %s\n", report.Style("+", "pass", color), report.Style(disp, "bold", color), verb)
	return err
}
