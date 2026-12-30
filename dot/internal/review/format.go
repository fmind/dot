package review

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/report"
)

func sanitizeForStream(w io.Writer, s string) string {
	if report.IsTTY(w) {
		return report.SanitizeText(s)
	}
	return s
}

func verdictTone(verdict string) string {
	switch verdict {
	case "PASS":
		return "pass"
	case "REVISE":
		return "warn"
	case "BLOCK", "ERROR":
		return "fail"
	default:
		return "dim"
	}
}

func severityTone(sev string) string {
	switch sev {
	case "P0":
		return "fail"
	case "P1":
		return "warn"
	case "P2":
		return "accent"
	default:
		return ""
	}
}

func nonEmptyStrings(items []string) []string {
	out := make([]string, 0, len(items))
	for _, s := range items {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

func writeStringListSection(w io.Writer, title string, items []string, color bool) error {
	filtered := nonEmptyStrings(items)
	if len(filtered) == 0 {
		return nil
	}
	if _, err := fmt.Fprintf(w, "\n%s\n", report.Style(title, "bold", color)); err != nil {
		return err
	}
	for _, item := range filtered {
		if _, err := fmt.Fprintf(w, "  - %s\n", sanitizeForStream(w, item)); err != nil {
			return err
		}
	}
	return nil
}

func writeFindingsSection(state *app.State, findings []ReviewFinding, quiet, color bool) error {
	if len(findings) == 0 {
		return nil
	}
	w := state.Stdout
	rows := make([][]string, len(findings))
	for i, f := range findings {
		rows[i] = []string{f.Severity, f.ID, f.Loc, f.Conf, f.Issue}
	}
	if err := report.WriteTable(w, []string{"SEVERITY", "ID", "LOC", "CONF", "ISSUE"}, rows, report.TableOptions{
		ColorMode: state.EffectiveColorMode(),
		CellStyle: func(_, c int, cell string) string {
			if c == 0 {
				return severityTone(cell)
			}
			if c == 1 {
				return "bold"
			}
			return ""
		},
	}); err != nil {
		return err
	}
	if quiet {
		return nil
	}
	for _, f := range findings {
		if f.Fix == "" {
			continue
		}
		id := sanitizeForStream(w, f.ID)
		if _, err := fmt.Fprintf(w, "  %s fix: %s\n", report.Style(id, "bold", color), sanitizeForStream(w, f.Fix)); err != nil {
			return err
		}
	}
	return nil
}

func writeSingleReviewText(state *app.State, agent string, result ReviewVerdict, quiet bool) error {
	w := state.Stdout
	color := state.UseColor(w)
	summary := sanitizeForStream(w, result.Summary)
	header := fmt.Sprintf("%s review (%s)", report.Style(result.Verdict, verdictTone(result.Verdict), color), sanitizeForStream(w, agent))
	if summary != "" {
		header += ": " + summary
	}
	if _, err := io.WriteString(w, header+"\n"); err != nil {
		return err
	}
	if err := writeFindingsSection(state, result.Findings, quiet, color); err != nil {
		return err
	}
	if quiet {
		return nil
	}
	if err := writeStringListSection(w, "Deletions", result.Deletions, color); err != nil {
		return err
	}
	return writeStringListSection(w, "Unverified", result.Unverified, color)
}

func writeAgentFixLines(w io.Writer, agentReports []AgentReview, color bool) error {
	for _, ar := range agentReports {
		for _, f := range ar.Findings {
			if f.Fix == "" {
				continue
			}
			label := sanitizeForStream(w, ar.Agent+" "+f.ID)
			if _, err := fmt.Fprintf(w, "  %s fix: %s\n", report.Style(label, "bold", color), sanitizeForStream(w, f.Fix)); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeMultiFindingsDetails(state *app.State, agentReports []AgentReview, combinedRows [][]string, color bool) error {
	w := state.Stdout
	if len(combinedRows) > 0 {
		if _, err := io.WriteString(w, "\n"); err != nil {
			return err
		}
		if err := report.WriteTable(w, []string{"AGENT", "SEVERITY", "ID", "LOC", "CONF", "ISSUE"}, combinedRows, report.TableOptions{
			ColorMode: state.EffectiveColorMode(),
			CellStyle: func(_, c int, cell string) string {
				if c == 0 || c == 2 {
					return "bold"
				}
				if c == 1 {
					return severityTone(cell)
				}
				return ""
			},
		}); err != nil {
			return err
		}
		if err := writeAgentFixLines(w, agentReports, color); err != nil {
			return err
		}
	}
	for _, ar := range agentReports {
		if err := writeStringListSection(w, ar.Agent+" Deletions", ar.Deletions, color); err != nil {
			return err
		}
		if err := writeStringListSection(w, ar.Agent+" Unverified", ar.Unverified, color); err != nil {
			return err
		}
	}
	return nil
}

func writeMultiReviewText(state *app.State, overall string, agentReports []AgentReview, quiet bool) error {
	w := state.Stdout
	color := state.UseColor(w)
	if _, err := fmt.Fprintf(w, "%s review (%d agents)\n", report.Style(overall, verdictTone(overall), color), len(agentReports)); err != nil {
		return err
	}
	summaryRows := make([][]string, len(agentReports))
	var combinedRows [][]string
	for i, ar := range agentReports {
		summary := ar.Summary
		if ar.Error != "" {
			summary = ar.Error
		}
		summaryRows[i] = []string{ar.Agent, ar.Verdict, strconv.Itoa(len(ar.Findings)), summary}
		for _, f := range ar.Findings {
			combinedRows = append(combinedRows, []string{ar.Agent, f.Severity, f.ID, f.Loc, f.Conf, f.Issue})
		}
	}
	if err := report.WriteTable(w, []string{"AGENT", "VERDICT", "FINDINGS", "SUMMARY"}, summaryRows, report.TableOptions{
		RightCols: []int{2},
		ColorMode: state.EffectiveColorMode(),
		CellStyle: func(_, c int, cell string) string {
			if c == 0 {
				return "bold"
			}
			if c == 1 {
				return verdictTone(cell)
			}
			return ""
		},
	}); err != nil {
		return err
	}
	if quiet {
		return nil
	}
	return writeMultiFindingsDetails(state, agentReports, combinedRows, color)
}

type dryRunReport struct {
	Mode            string     `json:"mode"`
	Harness         string     `json:"harness"`
	ReviewMode      string     `json:"review_mode"`
	Cwd             string     `json:"cwd"`
	Model           string     `json:"model,omitempty"`
	Effort          string     `json:"effort,omitempty"`
	Timeout         string     `json:"timeout"`
	Agents          []string   `json:"agents"`
	Base            string     `json:"base,omitempty"`
	ResolvedBase    string     `json:"resolved_base,omitempty"`
	EvidenceBytes   int64      `json:"evidence_bytes"`
	EvidenceWarning string     `json:"evidence_warning,omitempty"`
	Commands        [][]string `json:"commands,omitempty"`
}

func writeDryRunOutput(state *app.State, opts Options, rep dryRunReport) error {
	if opts.AsJSON {
		return report.WriteJSON(state.Stdout, rep)
	}
	w := state.Stdout
	color := state.UseColor(w)
	lines := [][2]string{
		{"harness", rep.Harness},
		{"mode", rep.ReviewMode},
	}
	if rep.Model != "" {
		lines = append(lines, [2]string{"model", rep.Model})
	}
	if rep.Effort != "" {
		lines = append(lines, [2]string{"effort", rep.Effort})
	}
	lines = append(lines,
		[2]string{"timeout", rep.Timeout},
		[2]string{"agents", strings.Join(rep.Agents, ", ")},
		[2]string{"evidence", fmt.Sprintf("%d bytes", rep.EvidenceBytes)},
		[2]string{"commands", fmt.Sprintf("%d planned %s invocation(s)", len(rep.Commands), rep.Harness)},
	)
	if rep.Base != "" {
		lines = append(lines, [2]string{"base", rep.Base})
	}
	if _, err := fmt.Fprintf(w, "%s review (%s)\n", report.Style("dry-run", "accent", color), rep.ReviewMode); err != nil {
		return err
	}
	for _, pair := range lines {
		if _, err := fmt.Fprintf(w, "  %s: %s\n", report.Style(pair[0], "dim", color), sanitizeForStream(w, pair[1])); err != nil {
			return err
		}
	}
	if rep.EvidenceWarning != "" {
		if _, err := fmt.Fprintf(w, "  %s: %s\n", report.Style("warning", "warn", color), sanitizeForStream(w, rep.EvidenceWarning)); err != nil {
			return err
		}
	}
	return nil
}
