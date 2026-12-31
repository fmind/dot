// Package doctor runs read-only workstation sync, Git signing, and agent hygiene checks.
package doctor

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
)

const probeTimeout = 45 * time.Second

// Options configures `dot doctor`.
type Options struct {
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

func runDoctor(ctx context.Context, s *app.State, home string) ([]CheckResult, error) {
	src, hasChezmoi, err := probeChezmoiSource(ctx, s, home)
	if err != nil {
		return nil, err
	}
	var syncOut, agentOut []CheckResult
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		out, err := syncResults(gctx, s, home, src, hasChezmoi)
		if err != nil {
			return err
		}
		gs, err := gitSigningResult(gctx, s, home)
		if err != nil {
			return err
		}
		out = append(out, gs)
		syncOut = out
		return nil
	})
	g.Go(func() error {
		out := make([]CheckResult, 0, len(agentSpecs)+2)
		for _, spec := range agentSpecs {
			out = append(out, inspectAgent(home, spec))
		}
		cb, err := contextBudgetResult(gctx, home)
		if err != nil {
			return err
		}
		out = append(out, cb, trustHygieneResult(home))
		agentOut = out
		return nil
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	out := make([]CheckResult, 0, len(syncOut)+len(agentOut))
	for _, item := range syncOut {
		item.Group = "sync"
		out = append(out, item)
	}
	for _, item := range agentOut {
		item.Group = "agents"
		out = append(out, item)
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
			NoColor: s.NoColor,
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
	home, err := s.ResolveHome()
	if err != nil {
		return err
	}
	results, err := runDoctor(ctx, s, home)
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
