package trust

import (
	"io"
	"strings"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/report"
)

func auditStatusStyle(status string) string {
	switch status {
	case "ok":
		return "pass"
	case "forbidden":
		return "fail"
	default:
		return "warn"
	}
}

func writeAuditListText(s *app.State, home string, entries []AuditEntry, quiet bool) error {
	if len(entries) == 0 {
		if quiet {
			return nil
		}
		_, err := io.WriteString(s.Stdout, "No trust entries found.\n")
		return err
	}
	rows := make([][]string, len(entries))
	for i, e := range entries {
		rows[i] = []string{report.DisplayPathInHome(e.Path, home), e.Status, strings.Join(e.Harnesses, ", ")}
	}
	return report.WriteTable(s.Stdout, []string{"PATH", "STATUS", "HARNESSES"}, rows, report.TableOptions{
		ColorMode: s.EffectiveColorMode(),
		CellStyle: func(_, c int, cell string) string {
			if c == 0 {
				return "bold"
			}
			if c == 1 {
				return auditStatusStyle(cell)
			}
			return "dim"
		},
	})
}

func writePruneJSON(w io.Writer, mode string, quiet bool, harnesses []string, pruned []PrunedEntry) error {
	if quiet && len(pruned) == 0 {
		return report.WriteJSON(w, struct {
			Mode   string `json:"mode"`
			Passed bool   `json:"passed"`
		}{
			Mode:   mode,
			Passed: true,
		})
	}
	return report.WriteJSON(w, struct {
		Mode      string        `json:"mode"`
		Passed    bool          `json:"passed"`
		Harnesses []string      `json:"harnesses"`
		Pruned    []PrunedEntry `json:"pruned"`
	}{
		Mode:      mode,
		Passed:    true,
		Harnesses: harnesses,
		Pruned:    pruned,
	})
}

func writePruneText(s *app.State, home string, pruned []PrunedEntry, dryRun, quiet bool) error {
	color := s.UseColor(s.Stdout)
	if len(pruned) == 0 {
		if quiet {
			return nil
		}
		_, err := io.WriteString(s.Stdout, report.Style("✓", "pass", color)+" No stale or forbidden trust entries found.\n")
		return err
	}
	verb := "pruned from "
	if dryRun {
		verb = "would prune from "
	}
	for _, e := range pruned {
		line := report.Style("-", "warn", color) + " " + report.Style(report.DisplayPathInHome(e.Path, home), "bold", color) + ": " + verb + strings.Join(e.Harnesses, ", ") + " (" + e.Reason + ")\n"
		if _, err := io.WriteString(s.Stdout, line); err != nil {
			return err
		}
	}
	return nil
}
