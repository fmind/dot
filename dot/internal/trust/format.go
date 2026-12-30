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

func writeAuditListText(s *app.State, home string, entries []AuditEntry, projects []AuditProject, quiet bool) error {
	if len(entries) == 0 && len(projects) == 0 {
		if quiet {
			return nil
		}
		_, err := io.WriteString(s.Stdout, "No trust entries found.\n")
		return err
	}
	if len(entries) > 0 {
		rows := make([][]string, len(entries))
		for i, e := range entries {
			rows[i] = []string{report.DisplayPathInHome(e.Path, home), e.Status, strings.Join(e.Harnesses, ", ")}
		}
		if err := report.WriteTable(s.Stdout, []string{"PATH", "STATUS", "HARNESSES"}, rows, report.TableOptions{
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
		}); err != nil {
			return err
		}
	}
	if len(projects) == 0 {
		return nil
	}
	if len(entries) > 0 {
		if _, err := io.WriteString(s.Stdout, "\n"); err != nil {
			return err
		}
	}
	rows := make([][]string, len(projects))
	for i, p := range projects {
		rows[i] = []string{p.File, p.Status, report.DisplayPathInHome(p.Path, home)}
	}
	return report.WriteTable(s.Stdout, []string{"PROJECT", "STATUS", "PATH"}, rows, report.TableOptions{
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

func writePruneJSON(w io.Writer, mode string, passed, quiet bool, harnesses []string, pruned []PrunedEntry, prunedProjects, manualForbidden []string) error {
	if quiet && passed && len(pruned) == 0 && len(prunedProjects) == 0 {
		return report.WriteJSON(w, struct {
			Mode   string `json:"mode"`
			Passed bool   `json:"passed"`
		}{
			Mode:   mode,
			Passed: passed,
		})
	}
	return report.WriteJSON(w, struct {
		Mode            string        `json:"mode"`
		Passed          bool          `json:"passed"`
		Harnesses       []string      `json:"harnesses"`
		Pruned          []PrunedEntry `json:"pruned"`
		PrunedProjects  []string      `json:"pruned_projects"`
		ManualForbidden []string      `json:"manual_forbidden,omitempty"`
	}{
		Mode:            mode,
		Passed:          passed,
		Harnesses:       harnesses,
		Pruned:          pruned,
		PrunedProjects:  prunedProjects,
		ManualForbidden: manualForbidden,
	})
}

func writePruneText(s *app.State, home string, pruned []PrunedEntry, prunedProjects, manualForbidden []string, dryRun, quiet bool) error {
	color := s.UseColor(s.Stdout)
	if len(pruned) == 0 && len(prunedProjects) == 0 && len(manualForbidden) == 0 {
		if quiet {
			return nil
		}
		_, err := io.WriteString(s.Stdout, report.Style("✓", "pass", color)+" No stale or forbidden trust entries found.\n")
		return err
	}
	verb := "pruned from "
	projVerb := "pruned project file"
	if dryRun {
		verb = "would prune from "
		projVerb = "would prune project file"
	}
	for _, e := range pruned {
		line := report.Style("-", "warn", color) + " " + report.Style(report.DisplayPathInHome(e.Path, home), "bold", color) + ": " + verb + strings.Join(e.Harnesses, ", ") + " (" + e.Reason + ")\n"
		if _, err := io.WriteString(s.Stdout, line); err != nil {
			return err
		}
	}
	for _, file := range prunedProjects {
		line := report.Style("-", "warn", color) + " " + report.Style(file, "bold", color) + ": " + projVerb + "\n"
		if _, err := io.WriteString(s.Stdout, line); err != nil {
			return err
		}
	}
	for _, file := range manualForbidden {
		line := report.Style("!", "fail", color) + " " + report.Style(file, "bold", color) + ": forbidden non-local project (edit or remove manually in ~/.gemini/config/projects)\n"
		if _, err := io.WriteString(s.Stdout, line); err != nil {
			return err
		}
	}
	return nil
}
