package contextbudget

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/report"
)

func writeContextOutput(s *app.State, rep Report, home string, opts Options) error {
	if opts.AsJSON {
		if !opts.Details {
			rep.Entries = nil
		}
		return report.WriteJSON(s.Stdout, rep)
	}
	if opts.Quiet && rep.Passed {
		return nil
	}
	if opts.Quiet && !rep.Passed {
		return writeCheckErrors(s.Stdout, rep)
	}
	return printReport(s.Stdout, rep, home, opts.Details, s.NoColor)
}

func printReport(w io.Writer, rep Report, home string, details, noColor bool) error {
	scopes := []string{"global", "local", "combined"}
	if err := writeBudgetSummaryTable(w, rep, scopes, noColor); err != nil {
		return err
	}
	if err := writeDuplicateSections(w, rep, home, report.UseColor(w, noColor)); err != nil {
		return err
	}
	if details {
		return writeTopOffenders(w, rep, 0, noColor)
	}
	if !rep.Passed {
		return writeTopOffenders(w, rep, 5, noColor)
	}
	return nil
}

func writeBudgetSummaryTable(w io.Writer, rep Report, scopes []string, noColor bool) error {
	rows := make([][]string, 0, len(scopes))
	for _, sc := range scopes {
		t := rep.Totals[sc]
		rem, srem, st := "-", "-", "-"
		if sc != "combined" {
			b, sb := rep.Budgets[sc], rep.SubagentBudgets[sc]
			rem = report.FormatInt(b.Remaining)
			srem = report.FormatInt(sb.Remaining)
			st = "OVER BUDGET"
			if b.Passed && sb.Passed {
				st = "PASS"
			}
		}
		rows = append(rows, []string{
			sc,
			report.FormatInt(t.AgentsEstimatedTokens),
			report.FormatInt(t.SkillIndexEstimatedTokens),
			report.FormatInt(t.ContextEstimatedTokens),
			rem,
			report.FormatInt(t.SubagentIndexEstimatedTokens),
			srem,
			report.FormatInt(t.StartupEstimatedTokens),
			st,
		})
	}
	primary := map[string]primaryAgentsStats{
		"global": primaryAgentsFor(rep.Entries, rep.Roots["global"].Agents),
		"local":  primaryAgentsFor(rep.Entries, rep.Roots["local"].Agents),
	}
	return report.WriteTable(w, []string{"SCOPE", "AGENTS", "SKILLS", "CONTEXT", "LEFT", "SUBAGENTS", "SUBLEFT", "STARTUP", "STATUS"}, rows, report.TableOptions{
		RightCols: []int{1, 2, 3, 4, 5, 6, 7},
		NoColor:   noColor,
		CellStyle: func(r, c int, cell string) string {
			return summaryCellStyle(primary, rows[r][0], c, cell)
		},
	})
}

func summaryCellStyle(primary map[string]primaryAgentsStats, scope string, col int, cell string) string {
	if cell == "-" {
		return "dim"
	}
	if col == 0 {
		return "bold"
	}
	if col == 1 {
		p := primary[scope]
		if scope == "global" && p.estimatedTokens > GlobalAgentsWarnTokens {
			return "warn"
		}
		if scope == "local" && (p.estimatedTokens > LocalAgentsWarnTokens || p.lines > LocalAgentsWarnLines) {
			return "warn"
		}
	}
	if col == 8 {
		if cell == "PASS" {
			return "pass"
		}
		return "fail"
	}
	if scope == "combined" {
		return "bold"
	}
	return ""
}

func writeDuplicateList(b *strings.Builder, title string, items []DuplicateItem, guidance, home string, color bool) {
	if len(items) == 0 {
		return
	}
	b.WriteString("\n" + report.Style(title, "fail", color) + "\n")
	for _, item := range items {
		b.WriteString("  " + report.Style(report.SanitizeText(item.Name), "bold", color) + "\n")
		for _, p := range item.Paths {
			b.WriteString("    " + report.SanitizeText(report.DisplayPathInHome(p, home)) + "\n")
		}
	}
	b.WriteString(guidance + "\n")
}

func writeDuplicateSections(w io.Writer, rep Report, home string, color bool) error {
	var b strings.Builder
	writeDuplicateList(&b, "Duplicate skill names (FAIL)", rep.Duplicates, DuplicateGuidance, home, color)
	writeDuplicateList(&b, "Duplicate subagent names (FAIL)", rep.DuplicateSubagents, DuplicateSubagentGuidance, home, color)
	if len(rep.Warnings) > 0 {
		b.WriteString("\n" + report.Style("Warnings (non-blocking)", "warn", color) + "\n")
		for _, warn := range rep.Warnings {
			b.WriteString("  " + report.SanitizeText(warn) + "\n")
		}
	}
	if b.Len() == 0 {
		return nil
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func startupChars(e Entry) int {
	if e.Kind == "agents" {
		return e.Characters
	}
	return e.DiscoveryCharacters
}

func startupTokens(e Entry) int {
	if e.Kind == "agents" {
		return e.EstimatedTokens
	}
	return e.DiscoveryEstimatedTokens
}

func matchesEntryKind(entryKind, filterKind string) bool {
	if filterKind == "" {
		return true
	}
	if filterKind == "context" {
		return entryKind == "agents" || entryKind == "skill"
	}
	return entryKind == filterKind
}

func topDiscoveryEntries(rep Report, scope, kind string, limit int) []Entry {
	var items []Entry
	for _, e := range rep.Entries {
		if (scope == "" || e.Scope == scope) && matchesEntryKind(e.Kind, kind) && startupChars(e) > 0 {
			items = append(items, e)
		}
	}
	slices.SortFunc(items, func(a, b Entry) int {
		return cmp.Or(
			cmp.Compare(startupChars(b), startupChars(a)),
			cmp.Compare(a.Scope, b.Scope),
			cmp.Compare(a.Name, b.Name),
		)
	})
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items
}

func writeTopOffenders(w io.Writer, rep Report, limit int, noColor bool) error {
	items := topDiscoveryEntries(rep, "", "", limit)
	if len(items) == 0 {
		return nil
	}
	if _, err := io.WriteString(w, "\n"); err != nil {
		return err
	}
	rows := make([][]string, 0, len(items))
	for _, e := range items {
		rows = append(rows, []string{
			e.Scope,
			e.Kind,
			report.SanitizeText(e.Name),
			report.FormatInt(startupTokens(e)),
			report.FormatInt(e.EstimatedTokens),
		})
	}
	return report.WriteTable(w, []string{"SCOPE", "KIND", "NAME", "DISC_TOK", "BODY_TOK"}, rows, report.TableOptions{
		RightCols: []int{3, 4},
		NoColor:   noColor,
		CellStyle: func(_, c int, _ string) string {
			if c == 2 {
				return "bold"
			}
			if c == 4 {
				return "dim"
			}
			return ""
		},
	})
}

func appendBudgetFailures(b *strings.Builder, rep Report, sc, kind, hint string, st BudgetStatus) {
	if st.Passed {
		return
	}
	fmt.Fprintf(b, "%s %s budget exceeded: %s >= %s estimated tokens; %s\n",
		capitalize(sc), kind, report.FormatInt(st.EstimatedTokens), report.FormatInt(st.LimitExclusive), hint)
	for _, e := range topDiscoveryEntries(rep, sc, kind, 5) {
		fmt.Fprintf(b, "  top %s %s: %s discovery tokens\n", e.Kind, report.SanitizeText(e.Name), report.FormatInt(startupTokens(e)))
	}
}

func writeCheckErrors(w io.Writer, rep Report) error {
	var b strings.Builder
	for _, sc := range []string{"global", "local"} {
		appendBudgetFailures(&b, rep, sc, "context", "trim AGENTS.md or skill descriptions.", rep.Budgets[sc])
	}
	for _, sc := range []string{"global", "local"} {
		appendBudgetFailures(&b, rep, sc, "subagent", "trim subagent descriptions.", rep.SubagentBudgets[sc])
	}
	for _, sec := range []struct {
		label    string
		items    []DuplicateItem
		guidance string
	}{
		{"skill", rep.Duplicates, DuplicateGuidance},
		{"subagent", rep.DuplicateSubagents, DuplicateSubagentGuidance},
	} {
		if len(sec.items) == 0 {
			continue
		}
		names := make([]string, len(sec.items))
		for i, item := range sec.items {
			names[i] = report.SanitizeText(item.Name)
		}
		fmt.Fprintf(&b, "Duplicate %s names: %s. %s\n", sec.label, strings.Join(names, ", "), sec.guidance)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
