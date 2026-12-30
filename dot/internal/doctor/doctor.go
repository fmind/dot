// Package doctor runs focused workstation secret-permission, sync, and agent hygiene checks.
package doctor

import (
	"context"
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

const probeTimeout = 45 * time.Second

// Options configures `dot doctor`.
type Options struct {
	Fix    bool
	Only   []string
	AsJSON bool
	Quiet  bool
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

func buildDoctorTasks(s *app.State, home, src string, hasChezmoi, fix bool, only map[string]bool) []doctorTask {
	var tasks []doctorTask
	add := func(group string, fn func(context.Context) ([]CheckResult, error)) {
		if wantGroup(only, group) {
			tasks = append(tasks, doctorTask{group: group, fn: fn})
		}
	}
	add("secrets", func(c context.Context) ([]CheckResult, error) {
		out := secretResults(home, fix, s.Getenv)
		gs, err := gitSigningResult(c, s, home)
		if err != nil {
			return nil, err
		}
		return append(out, gs), nil
	})
	add("sync", func(c context.Context) ([]CheckResult, error) { return syncResults(c, s, home, src, hasChezmoi) })
	add("agents", func(c context.Context) ([]CheckResult, error) {
		names := []string{"agy", "copilot", "pi"}
		out := make([]CheckResult, 0, len(names)+2)
		for _, n := range names {
			out = append(out, inspectAgent(home, n))
		}
		return append(out, contextBudgetResult(c, home), trustHygieneResult(home)), nil
	})
	return tasks
}

func runDoctor(ctx context.Context, s *app.State, home string, fix bool, only map[string]bool) ([]CheckResult, error) {
	var src string
	var hasChezmoi bool
	if wantGroup(only, "sync") {
		var err error
		src, hasChezmoi, err = s.ProbeChezmoiSource(ctx, nil)
		if err != nil {
			return nil, err
		}
	}
	tasks := buildDoctorTasks(s, home, src, hasChezmoi, fix, only)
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

func writeDiagnosticJSON(w io.Writer, checks []CheckResult) error {
	passed := !slices.ContainsFunc(checks, func(c CheckResult) bool { return c.Status == "fail" })
	return report.WriteJSON(w, struct {
		Scope  string        `json:"scope"`
		Passed bool          `json:"passed"`
		Checks []CheckResult `json:"checks"`
	}{
		Scope:  "workstation",
		Passed: passed,
		Checks: checks,
	})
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
	shown := filterAttention(results, quiet)
	if quiet && len(shown) == 0 {
		return nil
	}
	if len(shown) > 0 {
		rows := make([][]string, 0, len(shown))
		for _, item := range shown {
			detail := item.Details
			if item.Path != "" && item.Path != item.Name && !strings.Contains(detail, item.Path) {
				detail = item.Details + " (" + item.Path + ")"
			}
			rows = append(rows, []string{item.Group, item.Name, strings.ToUpper(item.Status), detail})
		}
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

// Run executes `dot doctor` and writes text or JSON output.
func Run(ctx context.Context, s *app.State, opts Options) error {
	only, err := parseOnlyGroups(opts.Only)
	if err != nil {
		return err
	}
	home, err := s.ResolveHome()
	if err != nil {
		return err
	}
	results, err := runDoctor(ctx, s, home, opts.Fix, only)
	if err != nil {
		return err
	}
	if opts.AsJSON {
		if err := writeDiagnosticJSON(s.Stdout, filterAttention(results, opts.Quiet)); err != nil {
			return err
		}
	} else if err := writeWorkstationText(s, results, opts.Quiet); err != nil {
		return err
	}
	if slices.ContainsFunc(results, func(r CheckResult) bool { return r.Status == "fail" }) {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}
