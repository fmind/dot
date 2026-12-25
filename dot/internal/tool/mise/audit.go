package mise

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

const auditTimeout = 120 * time.Second

// AuditOptions configures `dot tool mise audit`.
type AuditOptions struct {
	Dirs   []string
	Global bool
	AsJSON bool
	Quiet  bool
}

// AuditTarget describes one `mise audit` invocation.
type AuditTarget struct {
	Label string
	Dir   string
	Cmd   []string
	Env   map[string]string
}

// AuditFinding describes one vulnerability reported by `mise audit --json`.
type AuditFinding struct {
	Target  string   `json:"target"`
	Tool    string   `json:"tool"`
	Version string   `json:"version"`
	ID      string   `json:"id"`
	Fixed   []string `json:"fixed,omitempty"`
}

// AuditResult summarizes `mise audit` across one or more targets.
type AuditResult struct {
	Passed  bool           `json:"passed"`
	Targets []string       `json:"targets"`
	Fixable []AuditFinding `json:"fixable"`
	Unfixed []AuditFinding `json:"unfixed"`
}

type fixedVersions []string

func (f *fixedVersions) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*f = nil
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var list []string
		if err := json.Unmarshal(data, &list); err != nil {
			return err
		}
		*f = list
		return nil
	}
	var single string
	if err := json.Unmarshal(data, &single); err != nil {
		return err
	}
	if single != "" {
		*f = []string{single}
	}
	return nil
}

// AuditVuln describes one raw vulnerability record decoded from `mise audit --json`.
type AuditVuln struct {
	Source struct {
		Path string `json:"path"`
	} `json:"source"`
	Tool    string        `json:"tool"`
	Version string        `json:"version"`
	ID      string        `json:"id"`
	Fixed   fixedVersions `json:"fixed"`
}

// ParseAuditOutput validates and extracts vulnerabilities from `mise audit --json`.
func ParseAuditOutput(label string, res runner.CommandResult) ([]AuditVuln, error) {
	if res.ReturnCode != 0 && res.ReturnCode != 1 {
		detail := runner.DiagnosticLine(res.Stderr, 200)
		if detail == "" {
			detail = runner.DiagnosticLine(res.Stdout, 200)
		}
		return nil, fmt.Errorf("mise audit (%s): exit %d: %s", label, res.ReturnCode, detail)
	}
	var payload struct {
		Vulnerabilities []AuditVuln `json:"vulnerabilities"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &payload); err != nil {
		detail := runner.DiagnosticLine(res.Stderr, 200)
		if res.ReturnCode != 0 && detail != "" {
			return nil, fmt.Errorf("mise audit (%s): exit %d: %s", label, res.ReturnCode, detail)
		}
		if detail != "" {
			return nil, fmt.Errorf("mise audit (%s): invalid JSON: %w (%s)", label, err, detail)
		}
		return nil, fmt.Errorf("mise audit (%s): invalid JSON: %w", label, err)
	}
	if payload.Vulnerabilities == nil {
		return nil, fmt.Errorf("mise audit (%s): missing vulnerabilities list", label)
	}
	return payload.Vulnerabilities, nil
}

func collectAuditFindings(label string, vulns []AuditVuln, seen map[string]struct{}, res *AuditResult) {
	for _, v := range vulns {
		key := strings.Join([]string{v.Source.Path, v.Tool, v.Version, v.ID}, "\x00")
		if v.Source.Path != "" {
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
		}
		var fixed []string
		for _, fv := range v.Fixed {
			if s := strings.TrimSpace(fv); s != "" {
				fixed = append(fixed, s)
			}
		}
		finding := AuditFinding{
			Target:  label,
			Tool:    v.Tool,
			Version: v.Version,
			ID:      v.ID,
			Fixed:   fixed,
		}
		if len(fixed) > 0 {
			res.Fixable = append(res.Fixable, finding)
			res.Passed = false
		} else {
			res.Unfixed = append(res.Unfixed, finding)
		}
	}
}

func sortAuditFindings(items []AuditFinding) {
	slices.SortFunc(items, func(a, b AuditFinding) int {
		if c := strings.Compare(a.Target, b.Target); c != 0 {
			return c
		}
		if c := strings.Compare(a.Tool, b.Tool); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
}

// RunAuditTargets runs `mise audit --json` across targets, deduplicating findings and separating fixable from unfixed advisories.
func RunAuditTargets(ctx context.Context, r runner.Runner, targets []AuditTarget) (AuditResult, error) {
	res := AuditResult{
		Passed:  true,
		Targets: make([]string, 0, len(targets)),
		Fixable: []AuditFinding{},
		Unfixed: []AuditFinding{},
	}
	seen := make(map[string]struct{})
	for _, t := range targets {
		res.Targets = append(res.Targets, t.Label)
		out, err := r.Run(ctx, t.Cmd, runner.RunOptions{
			Dir:      t.Dir,
			Env:      t.Env,
			ExactEnv: len(t.Env) > 0,
			Timeout:  auditTimeout,
			Check:    false,
		})
		if err != nil {
			return AuditResult{}, err
		}
		vulns, err := ParseAuditOutput(t.Label, out)
		if err != nil {
			return AuditResult{}, err
		}
		collectAuditFindings(t.Label, vulns, seen, &res)
	}
	sortAuditFindings(res.Fixable)
	sortAuditFindings(res.Unfixed)
	return res, nil
}

// FormatFinding formats one AuditFinding as a single human-readable line.
func FormatFinding(f AuditFinding) string {
	base := fmt.Sprintf("%s: %s %s %s", f.Target, f.Tool, f.Version, f.ID)
	if len(f.Fixed) > 0 {
		return base + " fixed in " + strings.Join(f.Fixed, ", ")
	}
	return base + " (unfixed)"
}

func writeAuditText(stdout io.Writer, colorMode report.ColorMode, res AuditResult, quiet bool) error {
	color := report.UseColorMode(stdout, colorMode)
	if !quiet {
		for _, f := range res.Unfixed {
			if _, err := fmt.Fprintf(stdout, "%s %s\n", report.Style("warn:", "warn", color), FormatFinding(f)); err != nil {
				return err
			}
		}
	}
	for _, f := range res.Fixable {
		if _, err := fmt.Fprintf(stdout, "%s %s\n", report.Style("fail:", "fail", color), FormatFinding(f)); err != nil {
			return err
		}
	}
	if res.Passed {
		badge := report.Style("PASS", "pass", color)
		if len(res.Unfixed) == 0 || quiet {
			_, err := fmt.Fprintf(stdout, "%s mise audit (%s)\n", badge, strings.Join(res.Targets, ", "))
			return err
		}
		_, err := fmt.Fprintf(stdout, "%s mise audit (%s; %d unfixed advisory)\n", badge, strings.Join(res.Targets, ", "), len(res.Unfixed))
		return err
	}
	return nil
}

// RunAudit executes `dot tool mise audit` across requested project directories and optionally the global lock.
func RunAudit(ctx context.Context, st *app.State, opts AuditOptions) error {
	if err := st.RequireTools([][]string{{"mise"}}); err != nil {
		return err
	}
	dirs := opts.Dirs
	if len(dirs) == 0 {
		dirs = []string{"."}
	}
	targets := make([]AuditTarget, 0, len(dirs)+1)
	for _, dir := range dirs {
		targets = append(targets, AuditTarget{
			Label: dir,
			Dir:   dir,
			Cmd:   []string{"mise", "audit", "--no-global", "--json"},
		})
	}
	if opts.Global {
		home, err := st.ResolveHome()
		if err != nil {
			return err
		}
		targets = append(targets, AuditTarget{
			Label: "global",
			Dir:   home,
			Cmd:   []string{"mise", "audit", "--json"},
		})
	}
	res, err := RunAuditTargets(ctx, st.Runner, targets)
	if err != nil {
		return err
	}
	if opts.AsJSON {
		if opts.Quiet {
			res.Unfixed = []AuditFinding{}
		}
		if err := report.WriteJSON(st.Stdout, res); err != nil {
			return err
		}
		if !res.Passed {
			return &errs.SilentExitError{Code: 1}
		}
		return nil
	}
	if err := writeAuditText(st.Stdout, st.EffectiveColorMode(), res, opts.Quiet); err != nil {
		return err
	}
	if !res.Passed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}
