package repocheck

import (
	"fmt"
	"io"
	"strconv"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/report"
)

func writeRepoDetails(st *app.State, shown []RepoResult) error {
	color := report.UseColorMode(st.Stdout, st.EffectiveColorMode())
	for _, r := range shown {
		if len(r.Drifts) == 0 && len(r.Warnings) == 0 {
			continue
		}
		if _, err := fmt.Fprintf(st.Stdout, "\n%s\n", report.Style(report.SanitizeText(r.Name), "bold", color)); err != nil {
			return err
		}
		for _, d := range r.Drifts {
			if _, err := fmt.Fprintf(st.Stdout, "  %s %s\n", report.Style("drift:", "fail", color), report.SanitizeText(d)); err != nil {
				return err
			}
		}
		for _, w := range r.Warnings {
			if _, err := fmt.Fprintf(st.Stdout, "  %s %s\n", report.Style("warn:", "warn", color), report.SanitizeText(w)); err != nil {
				return err
			}
		}
	}
	return nil
}

func repoStatusStyle(_, c int, cell string) string {
	switch c {
	case 0:
		return "bold"
	case 3:
		if cell == "PASS" {
			return "pass"
		}
		if cell == "WARN" {
			return "warn"
		}
		return "fail"
	default:
		if cell == "0" {
			return "dim"
		}
		return ""
	}
}

func writeRepoReportText(st *app.State, shown []RepoResult, quiet bool) error {
	if quiet && len(shown) == 0 {
		return nil
	}
	if len(shown) == 0 {
		_, err := io.WriteString(st.Stdout, "No repositories found.\n")
		return err
	}
	rows := make([][]string, len(shown))
	for i, r := range shown {
		status := "PASS"
		if !r.Passed {
			status = "DRIFT"
		} else if len(r.Warnings) > 0 {
			status = "WARN"
		}
		rows[i] = []string{r.Name, r.Stack, r.Tier, status, strconv.Itoa(len(r.Drifts)), strconv.Itoa(len(r.Warnings))}
	}
	if err := report.WriteTable(st.Stdout, []string{"REPO", "STACK", "TIER", "STATUS", "DRIFTS", "WARNINGS"}, rows, report.TableOptions{
		RightCols: []int{4, 5},
		ColorMode: st.EffectiveColorMode(),
		CellStyle: repoStatusStyle,
	}); err != nil {
		return err
	}
	return writeRepoDetails(st, shown)
}
