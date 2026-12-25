// Package doctor runs local workstation health, permission, freshness, and headroom checks.
package doctor

import (
	"context"
	"fmt"
	"io"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

const (
	giB           = 1024 * 1024 * 1024
	diskFailGiB   = 10
	diskWarnGiB   = 20
	memoryFailGiB = 1
	probeTimeout  = 45 * time.Second
)

func probeConcurrency() int {
	return min(max(runtime.NumCPU()*2, 8), 16)
}

// Options configures `dot doctor`.
type Options struct {
	Fix      bool
	Deep     bool
	Headroom bool
	Details  bool
	Only     []string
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

func wantGroup(only map[string]bool, group string) bool {
	return len(only) == 0 || only[group]
}

type doctorTask struct {
	group string
	fn    func(context.Context) ([]CheckResult, error)
}

func buildDoctorTasks(s *app.State, cfg config.Config, home, src string, hasChezmoi, fix, deep bool, only map[string]bool) []doctorTask {
	var tasks []doctorTask
	add := func(group string, fn func(context.Context) ([]CheckResult, error)) {
		if wantGroup(only, group) {
			tasks = append(tasks, doctorTask{group: group, fn: fn})
		}
	}
	if deep || only["auth"] {
		add("auth", func(c context.Context) ([]CheckResult, error) { return authResults(c, s, cfg) })
	}
	add("secrets", func(c context.Context) ([]CheckResult, error) {
		out := secretResults(home, fix)
		gs, err := gitSigningResult(c, s, home)
		if err != nil {
			return nil, err
		}
		return append(out, gs), nil
	})
	add("sync", func(c context.Context) ([]CheckResult, error) { return syncResults(c, home, src) })
	add("systemd", func(c context.Context) ([]CheckResult, error) { return systemdResults(c, s) })
	add("docker", func(c context.Context) ([]CheckResult, error) { return dockerResults(c, s) })
	if wantGroup(only, "resources") {
		remedy := "free disk space or verify with `dot doctor --headroom`"
		disk := diskResults(home)
		for i := range disk {
			if disk[i].Status != "pass" {
				disk[i].Details += "; " + remedy
			}
		}
		tasks = append(tasks, doctorTask{group: "resources", fn: func(_ context.Context) ([]CheckResult, error) { return disk, nil }})
	}
	add("tools", func(c context.Context) ([]CheckResult, error) { return toolResults(c, s, deep) })
	add("install", func(c context.Context) ([]CheckResult, error) { return installResults(c, s, home, src, hasChezmoi) })
	add("agents", func(_ context.Context) ([]CheckResult, error) {
		names := []string{"agy", "copilot", "pi"}
		out := make([]CheckResult, 0, len(names)+2)
		for _, n := range names {
			out = append(out, inspectAgent(home, n))
		}
		return append(out, contextBudgetResult(home), trustHygieneResult(home)), nil
	})
	return tasks
}

func runDoctor(ctx context.Context, s *app.State, cfg config.Config, home string, fix, deep bool, only map[string]bool) ([]CheckResult, error) {
	var src string
	var hasChezmoi bool
	if wantGroup(only, "sync") || wantGroup(only, "install") {
		var err error
		src, hasChezmoi, err = resolveDoctorChezmoiSource(ctx, s, home)
		if err != nil {
			return nil, err
		}
	}
	tasks := buildDoctorTasks(s, cfg, home, src, hasChezmoi, fix, deep, only)
	probed := make(map[string][]CheckResult, len(tasks))
	if len(tasks) > 0 {
		probedList, err := runner.RunParallel(ctx, len(tasks), tasks, func(c context.Context, t doctorTask) ([]CheckResult, error) {
			return t.fn(c)
		})
		if err != nil {
			return nil, err
		}
		for i, t := range tasks {
			probed[t.group] = probedList[i]
		}
	}
	if wantGroup(only, "auth") && len(probed["auth"]) == 0 {
		probed["auth"] = []CheckResult{{Name: "authentication", Status: "skip", Details: "use --deep to probe providers", Condition: "skipped"}}
	}
	var out []CheckResult
	for _, group := range validDoctorGroups {
		if !wantGroup(only, group) {
			continue
		}
		for _, item := range probed[group] {
			item.Group = group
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

func writeDiagnosticJSON(w io.Writer, scope string, checks []CheckResult, caches []CacheUsage) error {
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
		Scope  string        `json:"scope"`
		Passed bool          `json:"passed"`
		Checks []CheckResult `json:"checks"`
		Caches []CacheUsage  `json:"caches,omitempty"`
	}{
		Scope:  scope,
		Passed: passed,
		Checks: checks,
		Caches: caches,
	})
}

func writeHeadroom(s *app.State, results []CheckResult, caches []CacheUsage, asJSON, quiet bool) error {
	shown := filterAttention(results, quiet)
	if asJSON {
		for i := range shown {
			shown[i].Group = "resources"
		}
		return writeDiagnosticJSON(s.Stdout, "headroom", shown, caches)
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
	badge := report.Style(verdict, strings.ToLower(verdict), s.UseColor(s.Stdout))
	if _, err := fmt.Fprintf(s.Stdout, "%s headroom: %s%s\n", badge, summary, lim); err != nil {
		return err
	}
	if len(caches) == 0 {
		return nil
	}
	rows := make([][]string, len(caches))
	for i, c := range caches {
		loc := c.Path
		if c.Details != "" {
			if loc != "" {
				loc += " (" + c.Details + ")"
			} else {
				loc = c.Details
			}
		}
		rows[i] = []string{c.Name, c.Human, loc}
	}
	if _, err := io.WriteString(s.Stdout, "\n"); err != nil {
		return err
	}
	return report.WriteTable(s.Stdout, []string{"CACHE", "SIZE", "PATH"}, rows, report.TableOptions{
		RightCols: []int{1},
		ColorMode: s.EffectiveColorMode(),
		CellStyle: func(_, c int, _ string) string {
			switch c {
			case 0:
				return "bold"
			case 2:
				return "dim"
			default:
				return ""
			}
		},
	})
}

func buildDoctorRows(shown []CheckResult, quiet bool) [][]string {
	var rows [][]string
	passedTools := 0
	unhealthyTools := 0
	for _, item := range shown {
		if !quiet && item.Group == "tools" && item.Status == "pass" {
			passedTools++
			continue
		}
		if item.Group == "tools" && item.Status != "pass" {
			unhealthyTools++
		}
		detail := item.Details
		if item.Path != "" && item.Path != item.Name && !strings.Contains(detail, item.Path) {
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
		detail := "all checked tools ready"
		if unhealthyTools > 0 {
			detail = fmt.Sprintf("%d checked tools ready", passedTools)
		}
		summaryRow := []string{"tools", fmt.Sprintf("tools (%d)", passedTools), "PASS", detail}
		rows = slices.Insert(rows, insertAt, summaryRow)
	}
	return rows
}

func writeDoctorSummary(s *app.State, results []CheckResult) error {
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
	badge := report.Style(verdict, strings.ToLower(verdict), s.UseColor(s.Stdout))
	_, err := fmt.Fprintf(s.Stdout, "%s doctor: %s\n", badge, strings.Join(parts, ", "))
	return err
}

func writeWorkstationText(s *app.State, results []CheckResult, quiet bool) error {
	if shown := filterAttention(results, quiet); len(shown) > 0 {
		rows := buildDoctorRows(shown, quiet)
		if err := report.WriteTable(s.Stdout, []string{"GROUP", "CHECK", "STATUS", "DETAILS"}, rows, report.TableOptions{
			ColorMode: s.EffectiveColorMode(),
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

func runWorkstationDoctor(ctx context.Context, s *app.State, home string, opts Options, only map[string]bool) ([]CheckResult, error) {
	cfg, err := s.Config()
	if err != nil {
		return nil, err
	}
	cleanup := func() {}
	if (opts.Deep || only["auth"]) && !opts.AsJSON {
		cleanup = report.StatusLineMode(s.Stderr, "Running workstation & auth diagnostics...", s.EffectiveColorMode())
	}
	results, err := runDoctor(ctx, s, cfg, home, opts.Fix, opts.Deep, only)
	cleanup()
	if err != nil {
		return nil, err
	}
	if opts.AsJSON {
		return results, writeDiagnosticJSON(s.Stdout, "workstation", filterAttention(results, opts.Quiet), nil)
	}
	return results, writeWorkstationText(s, results, opts.Quiet)
}

func runHeadroomDoctor(ctx context.Context, s *app.State, home string, opts Options) ([]CheckResult, error) {
	results, err := headroomResults(ctx, home, s.Runner, s.Timeout)
	if err != nil {
		return nil, err
	}
	var caches []CacheUsage
	if opts.Details {
		caches, err = cacheDetails(ctx, home, s.Runner, s.Timeout)
		if err != nil {
			return nil, err
		}
	}
	return results, writeHeadroom(s, results, caches, opts.AsJSON, opts.Quiet)
}

// Run executes `dot doctor` and writes text or JSON output.
func Run(ctx context.Context, s *app.State, opts Options) error {
	if opts.Details && !opts.Headroom {
		return errs.NewUsage("--details requires --headroom")
	}
	if opts.Details && opts.Quiet {
		return errs.NewUsage("--details cannot be combined with --quiet")
	}
	if opts.Headroom && (opts.Fix || opts.Deep) {
		return errs.NewUsage("--headroom cannot be combined with --fix or --deep")
	}
	if opts.Headroom && len(opts.Only) > 0 {
		return errs.NewUsage("--only cannot be combined with --headroom")
	}
	only, err := parseOnlyGroups(opts.Only)
	if err != nil {
		return err
	}
	home, err := s.ResolveHome()
	if err != nil {
		return err
	}
	var results []CheckResult
	if opts.Headroom {
		if s.ConfigExplicit {
			if _, err := s.Config(); err != nil {
				return err
			}
		}
		results, err = runHeadroomDoctor(ctx, s, home, opts)
	} else {
		results, err = runWorkstationDoctor(ctx, s, home, opts, only)
	}
	if err != nil {
		return err
	}
	if slices.ContainsFunc(results, func(r CheckResult) bool { return r.Status == "fail" }) {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}
