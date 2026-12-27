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
	case "BLOCK":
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

func strField(m map[string]any, key string) string { //allow:dynamic-map formats reviewer output matching caller-supplied JSON schema
	v, _ := m[key].(string)
	return v
}

func mapSlice(m map[string]any, key string) []map[string]any { //allow:dynamic-map formats reviewer output matching caller-supplied JSON schema
	raw, ok := m[key].([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(raw)) //allow:dynamic-map formats reviewer output matching caller-supplied JSON schema
	for _, item := range raw {
		if obj, ok := item.(map[string]any); ok { //allow:dynamic-map formats reviewer output matching caller-supplied JSON schema
			out = append(out, obj)
		}
	}
	return out
}

func stringSlice(m map[string]any, key string) []string { //allow:dynamic-map formats reviewer output matching caller-supplied JSON schema
	raw, ok := m[key].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

func writeStringListSection(w io.Writer, title string, items []string, color bool) error {
	if len(items) == 0 {
		return nil
	}
	if _, err := fmt.Fprintf(w, "\n%s\n", report.Style(title, "bold", color)); err != nil {
		return err
	}
	for _, item := range items {
		if _, err := fmt.Fprintf(w, "  - %s\n", sanitizeForStream(w, item)); err != nil {
			return err
		}
	}
	return nil
}

func writeFindingsSection(state *app.State, findings []map[string]any, quiet, color bool) error { //allow:dynamic-map formats reviewer output matching caller-supplied JSON schema
	if len(findings) == 0 {
		return nil
	}
	w := state.Stdout
	rows := make([][]string, len(findings))
	for i, f := range findings {
		rows[i] = []string{
			strField(f, "severity"),
			strField(f, "id"),
			strField(f, "loc"),
			strField(f, "conf"),
			strField(f, "issue"),
		}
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
		fix := strField(f, "fix")
		if fix == "" {
			continue
		}
		id := sanitizeForStream(w, strField(f, "id"))
		if _, err := fmt.Fprintf(w, "  %s fix: %s\n", report.Style(id, "bold", color), sanitizeForStream(w, fix)); err != nil {
			return err
		}
	}
	return nil
}

func writeSingleReviewText(state *app.State, agent string, result map[string]any, quiet bool) error { //allow:dynamic-map formats reviewer output matching caller-supplied JSON schema
	w := state.Stdout
	color := state.UseColor(w)
	verdict := strField(result, "verdict")
	summary := sanitizeForStream(w, strField(result, "summary"))
	header := fmt.Sprintf("%s review (%s)", report.Style(verdict, verdictTone(verdict), color), sanitizeForStream(w, agent))
	if summary != "" {
		header += ": " + summary
	}
	if _, err := io.WriteString(w, header+"\n"); err != nil {
		return err
	}
	if err := writeFindingsSection(state, mapSlice(result, "findings"), quiet, color); err != nil {
		return err
	}
	if quiet {
		return nil
	}
	if err := writeStringListSection(w, "Deletions", stringSlice(result, "deletions"), color); err != nil {
		return err
	}
	return writeStringListSection(w, "Unverified", stringSlice(result, "unverified"), color)
}

func writeMultiReviewText(state *app.State, overall string, agentReports []map[string]any, quiet bool) error { //allow:dynamic-map formats reviewer output matching caller-supplied JSON schema
	w := state.Stdout
	color := state.UseColor(w)
	if _, err := fmt.Fprintf(w, "%s review (%d agents)\n", report.Style(overall, verdictTone(overall), color), len(agentReports)); err != nil {
		return err
	}
	summaryRows := make([][]string, len(agentReports))
	var combinedRows [][]string
	for i, ar := range agentReports {
		agent := strField(ar, "agent")
		verdict := strField(ar, "verdict")
		findings := mapSlice(ar, "findings")
		summaryRows[i] = []string{agent, verdict, strconv.Itoa(len(findings)), strField(ar, "summary")}
		for _, f := range findings {
			combinedRows = append(combinedRows, []string{
				agent,
				strField(f, "severity"),
				strField(f, "id"),
				strField(f, "loc"),
				strField(f, "issue"),
			})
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
	if quiet || len(combinedRows) == 0 {
		return nil
	}
	if _, err := io.WriteString(w, "\n"); err != nil {
		return err
	}
	return report.WriteTable(w, []string{"AGENT", "SEVERITY", "ID", "LOC", "ISSUE"}, combinedRows, report.TableOptions{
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
	})
}

type dryRunReport struct {
	Mode          string     `json:"mode"`
	ReviewMode    string     `json:"review_mode"`
	Cwd           string     `json:"cwd"`
	Model         string     `json:"model"`
	Effort        string     `json:"effort,omitempty"`
	Timeout       string     `json:"timeout"`
	Agents        []string   `json:"agents"`
	Base          string     `json:"base,omitempty"`
	ResolvedBase  string     `json:"resolved_base,omitempty"`
	EvidenceBytes int64      `json:"evidence_bytes"`
	Commands      [][]string `json:"commands"`
}

func writeDryRunOutput(state *app.State, opts Options, rep dryRunReport) error {
	if opts.AsJSON {
		return report.WriteJSON(state.Stdout, rep)
	}
	w := state.Stdout
	color := state.UseColor(w)
	lines := [][2]string{
		{"mode", rep.ReviewMode},
		{"model", rep.Model},
		{"timeout", rep.Timeout},
		{"agents", strings.Join(rep.Agents, ", ")},
		{"evidence", fmt.Sprintf("%d bytes", rep.EvidenceBytes)},
		{"commands", fmt.Sprintf("%d planned agy invocation(s)", len(rep.Commands))},
	}
	if rep.Effort != "" {
		lines = append(lines[:2], append([][2]string{{"effort", rep.Effort}}, lines[2:]...)...)
	}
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
	return nil
}
