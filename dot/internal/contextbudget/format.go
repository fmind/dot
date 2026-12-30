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
		if opts.Quiet {
			return report.WriteJSON(s.Stdout, struct {
				Passed             bool                    `json:"passed"`
				Budgets            map[string]BudgetStatus `json:"budgets"`
				SubagentBudgets    map[string]BudgetStatus `json:"subagent_budgets"`
				Duplicates         []DuplicateItem         `json:"duplicates,omitempty"`
				DuplicateSubagents []DuplicateItem         `json:"duplicate_subagents,omitempty"`
				Warnings           []string                `json:"warnings,omitempty"`
			}{
				Passed:             rep.Passed,
				Budgets:            rep.Budgets,
				SubagentBudgets:    rep.SubagentBudgets,
				Duplicates:         rep.Duplicates,
				DuplicateSubagents: rep.DuplicateSubagents,
				Warnings:           rep.Warnings,
			})
		}
		if !opts.Details {
			rep.Entries = nil
		}
		return report.WriteJSON(s.Stdout, rep)
	}
	if opts.Check && opts.Quiet && rep.Passed {
		return nil
	}
	colorMode := s.EffectiveColorMode()
	if (opts.Check || opts.Quiet) && rep.Passed && !opts.Details {
		return writePassLine(s.Stdout, rep, opts.Quiet, colorMode)
	}
	if opts.Quiet && !rep.Passed {
		return writeCheckErrors(s.Stdout, rep)
	}
	return printReport(s.Stdout, rep, home, opts.Details, colorMode)
}

func printReport(w io.Writer, rep Report, home string, details bool, colorMode report.ColorMode) error {
	scopes := []string{"global", "local", "combined"}
	if err := writeBudgetSummaryTable(w, rep, scopes, colorMode); err != nil {
		return err
	}
	if err := writeDuplicateSections(w, rep, home, report.UseColorMode(w, colorMode)); err != nil {
		return err
	}
	if details {
		return writeTopOffenders(w, rep, 0, colorMode)
	}
	if !rep.Passed {
		return writeTopOffenders(w, rep, 5, colorMode)
	}
	return nil
}

func writeBudgetSummaryTable(w io.Writer, rep Report, scopes []string, colorMode report.ColorMode) error {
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
	return report.WriteTable(w, []string{"SCOPE", "AGENTS", "SKILLS", "CONTEXT", "LEFT", "SUBAGENTS", "SUBLEFT", "STARTUP", "STATUS"}, rows, report.TableOptions{
		RightCols: []int{1, 2, 3, 4, 5, 6, 7},
		ColorMode: colorMode,
		CellStyle: func(r, c int, cell string) string {
			return summaryCellStyle(rep, rows[r][0], c, cell)
		},
	})
}

func summaryCellStyle(rep Report, scope string, col int, cell string) string {
	if cell == "-" {
		return "dim"
	}
	if col == 0 {
		return "bold"
	}
	if col == 1 {
		if scope == "global" && rep.Totals[scope].AgentsEstimatedTokens > GlobalAgentsWarnTokens {
			return "warn"
		}
		if scope == "local" && (rep.Totals[scope].AgentsEstimatedTokens > LocalAgentsWarnTokens || rep.Totals[scope].AgentsLines > LocalAgentsWarnLines) {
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

func writeDuplicateList(w io.Writer, title string, items []DuplicateItem, guidance, home string, color bool) error {
	if len(items) == 0 {
		return nil
	}
	if _, err := io.WriteString(w, "\n"+report.Style(title, "fail", color)+"\n"); err != nil {
		return err
	}
	for _, item := range items {
		if _, err := io.WriteString(w, "  "+report.Style(report.SanitizeText(item.Name), "bold", color)+"\n"); err != nil {
			return err
		}
		for _, p := range item.Paths {
			if _, err := io.WriteString(w, "    "+report.SanitizeText(report.DisplayPathInHome(p, home))+"\n"); err != nil {
				return err
			}
		}
	}
	_, err := io.WriteString(w, guidance+"\n")
	return err
}

func writeDuplicateSections(w io.Writer, rep Report, home string, color bool) error {
	if err := writeDuplicateList(w, "Duplicate skill names (FAIL)", rep.Duplicates, DuplicateGuidance, home, color); err != nil {
		return err
	}
	if err := writeDuplicateList(w, "Duplicate subagent names (FAIL)", rep.DuplicateSubagents, DuplicateSubagentGuidance, home, color); err != nil {
		return err
	}
	if len(rep.Warnings) == 0 {
		return nil
	}
	if _, err := io.WriteString(w, "\n"+report.Style("Warnings (non-blocking)", "warn", color)+"\n"); err != nil {
		return err
	}
	for _, warn := range rep.Warnings {
		if _, err := io.WriteString(w, "  "+report.SanitizeText(warn)+"\n"); err != nil {
			return err
		}
	}
	return nil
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

func writeTopOffenders(w io.Writer, rep Report, limit int, colorMode report.ColorMode) error {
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
		ColorMode: colorMode,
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

func writeBudgetFailures(w io.Writer, rep Report, sc, kind, hint string, b BudgetStatus) error {
	if b.Passed {
		return nil
	}
	if _, err := fmt.Fprintf(w, "%s %s budget exceeded: %s >= %s estimated tokens; %s\n",
		capitalize(sc), kind, report.FormatInt(b.EstimatedTokens), report.FormatInt(b.LimitExclusive), hint); err != nil {
		return err
	}
	for _, e := range topDiscoveryEntries(rep, sc, kind, 5) {
		if _, err := fmt.Fprintf(w, "  top %s %s: %s discovery tokens\n", e.Kind, report.SanitizeText(e.Name), report.FormatInt(startupTokens(e))); err != nil {
			return err
		}
	}
	return nil
}

func writeCheckErrors(w io.Writer, rep Report) error {
	for _, sc := range []string{"global", "local"} {
		if err := writeBudgetFailures(w, rep, sc, "context", "trim AGENTS.md or skill descriptions.", rep.Budgets[sc]); err != nil {
			return err
		}
	}
	for _, sc := range []string{"global", "local"} {
		if err := writeBudgetFailures(w, rep, sc, "subagent", "trim subagent descriptions.", rep.SubagentBudgets[sc]); err != nil {
			return err
		}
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
		if _, err := fmt.Fprintf(w, "Duplicate %s names: %s. %s\n", sec.label, strings.Join(names, ", "), sec.guidance); err != nil {
			return err
		}
	}
	return nil
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func writePassLine(w io.Writer, rep Report, quiet bool, colorMode report.ColorMode) error {
	ctxParts := []string{
		"global " + report.FormatInt(rep.Budgets["global"].EstimatedTokens),
		"local " + report.FormatInt(rep.Budgets["local"].EstimatedTokens),
	}
	subParts := []string{
		"global " + report.FormatInt(rep.SubagentBudgets["global"].EstimatedTokens),
		"local " + report.FormatInt(rep.SubagentBudgets["local"].EstimatedTokens),
	}
	color := report.UseColorMode(w, colorMode)
	warnSuffix := ""
	if len(rep.Warnings) > 0 && !quiet {
		var parts []string
		if g := rep.Totals["global"].AgentsEstimatedTokens; g > GlobalAgentsWarnTokens {
			parts = append(parts, fmt.Sprintf("global AGENTS.md %s > %s", report.FormatInt(g), report.FormatInt(GlobalAgentsWarnTokens)))
		}
		if l := rep.Totals["local"].AgentsEstimatedTokens; l > LocalAgentsWarnTokens {
			parts = append(parts, fmt.Sprintf("local AGENTS.md %s > %s", report.FormatInt(l), report.FormatInt(LocalAgentsWarnTokens)))
		}
		if ll := rep.Totals["local"].AgentsLines; ll > LocalAgentsWarnLines {
			parts = append(parts, fmt.Sprintf("local AGENTS.md %s > %s lines", report.FormatInt(ll), report.FormatInt(LocalAgentsWarnLines)))
		}
		if len(parts) > 0 {
			warnSuffix = "; " + report.Style("WARN", "warn", color) + " " + strings.Join(parts, ", ")
		}
	}
	_, err := fmt.Fprintf(w, "%s context < %s (%s); subagents < %s (%s)%s\n",
		report.Style("PASS", "pass", color),
		report.FormatInt(ContextTokenLimit), strings.Join(ctxParts, ", "),
		report.FormatInt(SubagentTokenLimit), strings.Join(subParts, ", "),
		warnSuffix,
	)
	return err
}
