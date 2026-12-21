package doctor

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/state"
)

// Schema is the versioned JSON schema identifier for `dot doctor --json`.
const Schema = "dot.diagnostics/v1"

const (
	giB              = 1024 * 1024 * 1024
	diskFailGiB      = 10
	diskWarnGiB      = 20
	memoryFailGiB    = 1
	probeConcurrency = 4
	probeTimeout     = 45 * time.Second
)

// Options configures `dot doctor`.
type Options struct {
	Fix      bool
	Deep     bool
	Headroom bool
	AsJSON   bool
	Quiet    bool
}

// CheckResult represents one workstation health check outcome.
type CheckResult struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	Condition string `json:"condition,omitempty"`
	Path      string `json:"path,omitempty"`
	Details   string `json:"details,omitempty"`
	Group     string `json:"group,omitempty"`
}

func runDoctor(ctx context.Context, s *state.State, fix, deep bool) ([]CheckResult, error) {
	home := s.HomeDir()
	remedy := "free disk space or verify with `dot doctor --headroom`"
	disk := diskResults(home)
	for i := range disk {
		if disk[i].Status != "pass" {
			disk[i].Details += "; " + remedy
		}
	}
	type task struct {
		group string
		fn    func(context.Context) ([]CheckResult, error)
	}
	tasks := []task{
		{"docker", func(c context.Context) ([]CheckResult, error) { return dockerResults(c, s) }},
		{"tools", func(c context.Context) ([]CheckResult, error) { return toolResults(c, s, deep) }},
		{"install", func(c context.Context) ([]CheckResult, error) { return installResults(c, s) }},
		{"agents", func(_ context.Context) ([]CheckResult, error) {
			names := []string{"agy", "copilot", "pi"}
			out := make([]CheckResult, len(names))
			for i, n := range names {
				out[i] = inspectAgent(home, n)
			}
			return out, nil
		}},
	}
	if deep {
		tasks = append([]task{{"auth", func(c context.Context) ([]CheckResult, error) { return authResults(c, s) }}}, tasks...)
	}
	probedList, err := runner.RunParallel(ctx, len(tasks), tasks, func(c context.Context, t task) ([]CheckResult, error) {
		return t.fn(c)
	})
	if err != nil {
		return nil, err
	}
	probed := make(map[string][]CheckResult, len(tasks))
	for i, t := range tasks {
		probed[t.group] = probedList[i]
	}
	authGroup := probed["auth"]
	if len(authGroup) == 0 {
		authGroup = []CheckResult{{Name: "authentication", Status: "skip", Details: "use --deep to probe providers"}}
	}
	ordered := []struct {
		group string
		items []CheckResult
	}{
		{"auth", authGroup},
		{"secrets", secretResults(home, fix)},
		{"docker", probed["docker"]},
		{"resources", disk},
		{"tools", probed["tools"]},
		{"install", probed["install"]},
		{"agents", probed["agents"]},
	}
	var out []CheckResult
	for _, sec := range ordered {
		for _, item := range sec.items {
			item.Group = sec.group
			out = append(out, item)
		}
	}
	return out, nil
}

func filterAttention(results []CheckResult, quiet bool) []CheckResult {
	if !quiet {
		return results
	}
	out := make([]CheckResult, 0)
	for _, r := range results {
		if r.Status == "fail" || r.Status == "warn" {
			out = append(out, r)
		}
	}
	return out
}

func writeDiagnosticJSON(w io.Writer, scope string, checks []CheckResult) error {
	passed := true
	for _, c := range checks {
		if c.Status == "fail" {
			passed = false
			break
		}
	}
	if checks == nil {
		checks = []CheckResult{}
	}
	return report.WriteJSON(w, struct {
		Schema string        `json:"schema"`
		Scope  string        `json:"scope"`
		Passed bool          `json:"passed"`
		Checks []CheckResult `json:"checks"`
	}{
		Schema: Schema,
		Scope:  scope,
		Passed: passed,
		Checks: checks,
	})
}

func writeHeadroom(s *state.State, results []CheckResult, asJSON, quiet bool) error {
	shown := filterAttention(results, quiet)
	if asJSON {
		for i := range shown {
			shown[i].Group = "resources"
		}
		return writeDiagnosticJSON(s.Stdout, "headroom", shown)
	}
	verdict := "PASS"
	for _, st := range []string{"fail", "warn"} {
		if slices.ContainsFunc(results, func(r CheckResult) bool { return r.Status == st }) {
			verdict = strings.ToUpper(st)
			break
		}
	}
	parts := make([]string, 0, len(shown))
	for _, r := range shown {
		part := r.Name + " " + r.Details
		if r.Path != "" {
			part += " (" + r.Path + ")"
		}
		if r.Status != "pass" {
			part += " [" + r.Status + "]"
		}
		parts = append(parts, part)
	}
	summary := fmt.Sprintf("%d passed", len(results))
	if len(parts) > 0 {
		summary = strings.Join(parts, "; ")
	}
	lim := ""
	if verdict != "PASS" {
		lim = fmt.Sprintf(" (limits: disk %d GiB, warn %d GiB; memory %d GiB)", diskFailGiB, diskWarnGiB, memoryFailGiB)
	}
	badge := report.Style(verdict, strings.ToLower(verdict), report.UseColor(s.Stdout, s.NoColor))
	_, err := fmt.Fprintf(s.Stdout, "%s headroom: %s%s\n", badge, summary, lim)
	return err
}

func buildDoctorRows(shown []CheckResult, quiet bool) [][]string {
	var rows [][]string
	passedTools := 0
	for _, item := range shown {
		if !quiet && item.Group == "tools" && item.Status == "pass" {
			passedTools++
			continue
		}
		detail := item.Details
		if item.Name == "disk" && item.Path != "" {
			detail = item.Details + " (" + item.Path + ")"
		}
		rows = append(rows, []string{item.Group, item.Name, strings.ToUpper(item.Status), detail})
	}
	if passedTools > 0 {
		insertAt := len(rows)
		for i, r := range rows {
			if r[0] == "install" || r[0] == "agents" {
				insertAt = i
				break
			}
		}
		summaryRow := []string{"tools", fmt.Sprintf("tools (%d)", passedTools), "PASS", "all checked tools ready"}
		rows = slices.Insert(rows, insertAt, summaryRow)
	}
	return rows
}

func writeDoctorSummary(s *state.State, results []CheckResult) error {
	verdict := "PASS"
	for _, st := range []string{"fail", "warn"} {
		if slices.ContainsFunc(results, func(r CheckResult) bool { return r.Status == st }) {
			verdict = strings.ToUpper(st)
			break
		}
	}
	var parts []string
	for _, pair := range [][2]string{{"fail", "failed"}, {"warn", "warned"}, {"pass", "passed"}, {"skip", "skipped"}} {
		n := 0
		for _, r := range results {
			if r.Status == pair[0] {
				n++
			}
		}
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, pair[1]))
		}
	}
	badge := report.Style(verdict, strings.ToLower(verdict), report.UseColor(s.Stdout, s.NoColor))
	_, err := fmt.Fprintf(s.Stdout, "%s doctor: %s\n", badge, strings.Join(parts, ", "))
	return err
}

func writeWorkstationText(s *state.State, results []CheckResult, quiet bool) error {
	if shown := filterAttention(results, quiet); len(shown) > 0 {
		rows := buildDoctorRows(shown, quiet)
		if err := report.WriteTable(s.Stdout, []string{"GROUP", "CHECK", "STATUS", "DETAILS"}, rows, report.TableOptions{
			NoColor: s.NoColor,
			Clip:    true,
			CellStyle: func(r, c int, cell string) string {
				switch c {
				case 0:
					return "dim"
				case 1:
					return "bold"
				case 2:
					return strings.ToLower(cell)
				default:
					if rows[r][2] == "SKIP" {
						return "dim"
					}
					return ""
				}
			},
		}); err != nil {
			return err
		}
	}
	if quiet {
		return writeDoctorSummary(s, results)
	}
	return nil
}

// Run executes `dot doctor` and writes text or JSON output.
func Run(ctx context.Context, s *state.State, opts Options) error {
	var results []CheckResult
	if opts.Headroom {
		if opts.Fix || opts.Deep {
			return errs.NewUsage("--headroom cannot be combined with --fix or --deep")
		}
		results = headroomResults(s.HomeDir())
		if err := writeHeadroom(s, results, opts.AsJSON, opts.Quiet); err != nil {
			return err
		}
	} else {
		if _, err := s.Config(); err != nil {
			return err
		}
		cleanup := func() {}
		if opts.Deep && !opts.AsJSON {
			cleanup = report.StatusLine(s.Stderr, "Running workstation & auth diagnostics...", s.NoColor)
		}
		var err error
		results, err = runDoctor(ctx, s, opts.Fix, opts.Deep)
		cleanup()
		if err != nil {
			return err
		}
		if opts.AsJSON {
			if err := writeDiagnosticJSON(s.Stdout, "workstation", filterAttention(results, opts.Quiet)); err != nil {
				return err
			}
		} else if err := writeWorkstationText(s, results, opts.Quiet); err != nil {
			return err
		}
	}
	if slices.ContainsFunc(results, func(r CheckResult) bool { return r.Status == "fail" }) {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}
