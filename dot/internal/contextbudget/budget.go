// Package contextbudget measures startup token budgets and duplicate names for AGENTS.md, skills, and subagents.
package contextbudget

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
)

// Discovery budget ceilings and warning thresholds.
const (
	ContextTokenLimit      = 5000
	GlobalAgentsWarnTokens = 2200
	LocalAgentsWarnTokens  = 1200
	SubagentTokenLimit     = 2000
)

// DuplicateGuidance explains how to resolve colliding skill names.
var DuplicateGuidance = dupGuidance("skill")

// DuplicateSubagentGuidance explains how to resolve colliding subagent names.
var DuplicateSubagentGuidance = dupGuidance("subagent")

func dupGuidance(kind string) string {
	return "Hosts resolve duplicate " + kind + " names differently (scope precedence, both listed, or an arbitrary winner). Rename one " + kind + " or remove a copy so each name is unique across global and local scopes."
}

// Options configures `dot context`.
type Options struct {
	Project string
	Source  string
	Check   bool
	Details bool
	AsJSON  bool
	Quiet   bool
}

// RootPaths lists the measured instruction, skill, and subagent paths for one scope.
type RootPaths struct {
	Agents    string `json:"agents"`
	Skills    string `json:"skills"`
	Subagents string `json:"subagents"`
}

// ScopeTotals holds character and estimated token counts for one scope.
type ScopeTotals struct {
	AgentsFiles                         int `json:"agents_files"`
	Skills                              int `json:"skills"`
	Subagents                           int `json:"subagents"`
	AgentsCharacters                    int `json:"agents_characters"`
	AgentsEstimatedTokens               int `json:"agents_estimated_tokens"`
	SkillIndexCharacters                int `json:"skill_index_characters"`
	SkillIndexEstimatedTokens           int `json:"skill_index_estimated_tokens"`
	SubagentIndexCharacters             int `json:"subagent_index_characters"`
	SubagentIndexEstimatedTokens        int `json:"subagent_index_estimated_tokens"`
	ContextEstimatedTokens              int `json:"context_estimated_tokens"`
	StartupEstimatedTokens              int `json:"startup_estimated_tokens"`
	OnDemandSkillFileEstimatedTokens    int `json:"on_demand_skill_file_estimated_tokens"`
	OnDemandSubagentFileEstimatedTokens int `json:"on_demand_subagent_file_estimated_tokens"`
}

// BudgetStatus reports headroom against one exclusive token ceiling.
type BudgetStatus struct {
	LimitExclusive  int  `json:"limit_exclusive"`
	EstimatedTokens int  `json:"estimated_tokens"`
	Remaining       int  `json:"remaining"`
	Passed          bool `json:"passed"`
}

// Report is the full `dot context --json` report.
type Report struct {
	Measurement        string                  `json:"measurement"`
	Coverage           string                  `json:"coverage"`
	Roots              map[string]RootPaths    `json:"roots"`
	Totals             map[string]ScopeTotals  `json:"totals"`
	Budgets            map[string]BudgetStatus `json:"budgets"`
	SubagentBudgets    map[string]BudgetStatus `json:"subagent_budgets"`
	Passed             bool                    `json:"passed"`
	Duplicates         []DuplicateItem         `json:"duplicates"`
	DuplicateSubagents []DuplicateItem         `json:"duplicate_subagents"`
	Warnings           []string                `json:"warnings"`
	Entries            []Entry                 `json:"entries,omitempty"`
}

func computeTotals(entries []Entry) ScopeTotals {
	var t ScopeTotals
	var skillBody, subagentBody int
	for _, e := range entries {
		switch e.Kind {
		case "agents":
			t.AgentsFiles++
			t.AgentsCharacters += e.Characters
		case "skill":
			t.Skills++
			t.SkillIndexCharacters += e.DiscoveryCharacters
			skillBody += e.Characters
		case "subagent":
			t.Subagents++
			t.SubagentIndexCharacters += e.DiscoveryCharacters
			subagentBody += e.Characters
		}
	}
	t.AgentsEstimatedTokens = EstimatedTokens(t.AgentsCharacters)
	t.SkillIndexEstimatedTokens = EstimatedTokens(t.SkillIndexCharacters)
	t.SubagentIndexEstimatedTokens = EstimatedTokens(t.SubagentIndexCharacters)
	t.ContextEstimatedTokens = EstimatedTokens(t.AgentsCharacters + t.SkillIndexCharacters)
	t.StartupEstimatedTokens = EstimatedTokens(t.AgentsCharacters + t.SkillIndexCharacters + t.SubagentIndexCharacters)
	t.OnDemandSkillFileEstimatedTokens = EstimatedTokens(skillBody)
	t.OnDemandSubagentFileEstimatedTokens = EstimatedTokens(subagentBody)
	return t
}

func makeBudget(estimated, limit int) BudgetStatus {
	return BudgetStatus{
		LimitExclusive:  limit,
		EstimatedTokens: estimated,
		Remaining:       limit - 1 - estimated,
		Passed:          estimated < limit,
	}
}

func resolveRoot(raw, home string) (string, error) {
	expanded := fsx.ExpandPath(raw, home)
	abs, err := filepath.Abs(expanded)
	if err != nil {
		return "", errors.New("invalid path " + raw + ": " + err.Error())
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return abs, nil
		}
		return "", errors.New("invalid path " + raw + ": " + err.Error())
	}
	return resolved, nil
}

func isValidContextSource(dir string) bool {
	info, aErr := os.Stat(filepath.Join(dir, "dot_agents", "AGENTS.md"))
	return isDirFollowing(filepath.Join(dir, "skills")) && aErr == nil && info.Mode().IsRegular()
}

func resolveGlobalRoots(globalRoot, source, home string) (agents, skills, subagents string, err error) {
	if source != "" {
		src, err := resolveRoot(source, home)
		if err != nil {
			return "", "", "", err
		}
		if !isValidContextSource(src) {
			return "", "", "", app.SourceNotFoundError("invalid dot source: "+src+"; expected skills/ and dot_agents/AGENTS.md", src, isValidContextSource)
		}
		return filepath.Join(src, "dot_agents", "AGENTS.md"), filepath.Join(src, "skills"), filepath.Join(src, "dot_agents", "supagents"), nil
	}
	if globalRoot == "" {
		globalRoot = "~/.agents"
	}
	root, err := resolveRoot(globalRoot, home)
	if err != nil {
		return "", "", "", err
	}
	return filepath.Join(root, "AGENTS.md"), filepath.Join(root, "skills"), filepath.Join(root, "supagents"), nil
}

// GlobalScope caches resolved global instruction, skill, and subagent paths and entries across multiple BuildReportWithGlobal calls.
type GlobalScope struct {
	Agents    string
	Skills    string
	Subagents string
	Entries   []Entry
}

// LoadGlobalScope resolves and measures the global context scope once for reuse across repositories.
func LoadGlobalScope(globalRoot, source, home string) (GlobalScope, error) {
	globalAgents, globalSkills, globalSubagents, err := resolveGlobalRoots(globalRoot, source, home)
	if err != nil {
		return GlobalScope{}, err
	}
	entries, err := scopeEntries(globalAgents, globalSkills, globalSubagents, "global")
	if err != nil {
		return GlobalScope{}, err
	}
	return GlobalScope{
		Agents:    globalAgents,
		Skills:    globalSkills,
		Subagents: globalSubagents,
		Entries:   entries,
	}, nil
}

// BuildReport computes discovery token budgets and duplicate names across global and project scopes.
func BuildReport(project, globalRoot, source, home string) (Report, error) {
	global, err := LoadGlobalScope(globalRoot, source, home)
	if err != nil {
		return Report{}, err
	}
	return BuildReportWithGlobal(project, global, home)
}

// BuildReportWithGlobal computes discovery token budgets and duplicates reusing a preloaded GlobalScope.
func BuildReportWithGlobal(project string, global GlobalScope, home string) (Report, error) {
	if project == "" {
		project = "."
	}
	proj, err := resolveRoot(project, home)
	if err != nil {
		return Report{}, err
	}
	if !isDirFollowing(proj) {
		return Report{}, errors.New("project directory does not exist: " + proj)
	}
	globalAgents, globalSkills, globalSubagents, globalEntries := global.Agents, global.Skills, global.Subagents, global.Entries
	localAgents := filepath.Join(proj, "AGENTS.md")
	localSkills := filepath.Join(proj, ".agents", "skills")
	localSubagents := filepath.Join(proj, ".agents", "supagents")

	localEntries, err := scopeEntries(localAgents, localSkills, localSubagents, "local")
	if err != nil {
		return Report{}, err
	}
	allEntries := make([]Entry, 0, len(globalEntries)+len(localEntries))
	allEntries = append(allEntries, globalEntries...)
	allEntries = append(allEntries, localEntries...)
	combined := dedupeEntries(allEntries)
	dups := duplicateEntries(combined, "skill")
	dupSubs, err := duplicateSubagents(proj, combined)
	if err != nil {
		return Report{}, err
	}
	totals := map[string]ScopeTotals{
		"global":   computeTotals(globalEntries),
		"local":    computeTotals(localEntries),
		"combined": computeTotals(combined),
	}
	budgets := map[string]BudgetStatus{
		"global": makeBudget(totals["global"].ContextEstimatedTokens, ContextTokenLimit),
		"local":  makeBudget(totals["local"].ContextEstimatedTokens, ContextTokenLimit),
	}
	subBudgets := map[string]BudgetStatus{
		"global": makeBudget(totals["global"].SubagentIndexEstimatedTokens, SubagentTokenLimit),
		"local":  makeBudget(totals["local"].SubagentIndexEstimatedTokens, SubagentTokenLimit),
	}
	warnings := []string{}
	if g := totals["global"].AgentsEstimatedTokens; g > GlobalAgentsWarnTokens {
		warnings = append(warnings, fmt.Sprintf("Global AGENTS.md is %s estimated tokens (> %s target); move channel craft or tool workflows into skills/.", report.FormatInt(g), report.FormatInt(GlobalAgentsWarnTokens)))
	}
	if l := totals["local"].AgentsEstimatedTokens; l > LocalAgentsWarnTokens {
		warnings = append(warnings, fmt.Sprintf("Local AGENTS.md is %s estimated tokens (> %s target); move procedures to .agents/skills/ and user guides to docs/.", report.FormatInt(l), report.FormatInt(LocalAgentsWarnTokens)))
	}
	passed := budgets["global"].Passed && budgets["local"].Passed && subBudgets["global"].Passed && subBudgets["local"].Passed && len(dups) == 0 && len(dupSubs) == 0
	return Report{
		Measurement: "ceil(characters / 4); portable estimate, not host tokenization or billing",
		Coverage:    "Shared roots only; excludes host/plugin catalogs, ancestor/nested instructions and references. Combined counts identical resolved files once; distinct same-name skills or subagents both count and fail --check.",
		Roots: map[string]RootPaths{
			"global": {Agents: globalAgents, Skills: globalSkills, Subagents: globalSubagents},
			"local":  {Agents: localAgents, Skills: localSkills, Subagents: localSubagents},
		},
		Totals:             totals,
		Budgets:            budgets,
		SubagentBudgets:    subBudgets,
		Passed:             passed,
		Duplicates:         dups,
		DuplicateSubagents: dupSubs,
		Warnings:           warnings,
		Entries:            allEntries,
	}, nil
}

// FailureReasons formats failing budget ceilings and duplicate counts across the requested scopes
// (defaulting to all present non-combined scopes when none are specified).
func (r Report) FailureReasons(scopes ...string) []string {
	if len(scopes) == 0 {
		for _, sc := range []string{"global", "local"} {
			if _, ok := r.Budgets[sc]; ok {
				scopes = append(scopes, sc)
			}
		}
	}
	var reasons []string
	for _, sc := range scopes {
		prefix := ""
		if len(scopes) > 1 {
			prefix = sc + " "
		}
		if b, ok := r.Budgets[sc]; ok && !b.Passed {
			reasons = append(reasons, fmt.Sprintf("%scontext %d >= %d", prefix, b.EstimatedTokens, b.LimitExclusive))
		}
		if sb, ok := r.SubagentBudgets[sc]; ok && !sb.Passed {
			reasons = append(reasons, fmt.Sprintf("%ssubagents %d >= %d", prefix, sb.EstimatedTokens, sb.LimitExclusive))
		}
	}
	if len(r.Duplicates) > 0 {
		reasons = append(reasons, fmt.Sprintf("%d duplicate skill(s)", len(r.Duplicates)))
	}
	if len(r.DuplicateSubagents) > 0 {
		reasons = append(reasons, fmt.Sprintf("%d duplicate subagent(s)", len(r.DuplicateSubagents)))
	}
	return reasons
}

// BuildGlobalReport computes discovery token budgets and duplicates for global ~/.agents roots only.
func BuildGlobalReport(home string) (Report, error) {
	global, err := LoadGlobalScope("", "", home)
	if err != nil {
		return Report{}, err
	}
	unique := dedupeEntries(global.Entries)
	dups := duplicateEntries(unique, "skill")
	dupSubs := duplicateEntries(unique, "subagent")
	totals := map[string]ScopeTotals{
		"global": computeTotals(unique),
	}
	budgets := map[string]BudgetStatus{
		"global": makeBudget(totals["global"].ContextEstimatedTokens, ContextTokenLimit),
	}
	subBudgets := map[string]BudgetStatus{
		"global": makeBudget(totals["global"].SubagentIndexEstimatedTokens, SubagentTokenLimit),
	}
	warnings := []string{}
	if g := totals["global"].AgentsEstimatedTokens; g > GlobalAgentsWarnTokens {
		warnings = append(warnings, fmt.Sprintf("Global AGENTS.md is %s estimated tokens (> %s target); move channel craft or tool workflows into skills/.", report.FormatInt(g), report.FormatInt(GlobalAgentsWarnTokens)))
	}
	passed := budgets["global"].Passed && subBudgets["global"].Passed && len(dups) == 0 && len(dupSubs) == 0
	return Report{
		Measurement: "ceil(characters / 4); portable estimate, not host tokenization or billing",
		Coverage:    "Global shared roots only (~/.agents).",
		Roots: map[string]RootPaths{
			"global": {Agents: global.Agents, Skills: global.Skills, Subagents: global.Subagents},
		},
		Totals:             totals,
		Budgets:            budgets,
		SubagentBudgets:    subBudgets,
		Passed:             passed,
		Duplicates:         dups,
		DuplicateSubagents: dupSubs,
		Warnings:           warnings,
		Entries:            global.Entries,
	}, nil
}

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
	colorMode := s.EffectiveColorMode()
	if (opts.Check || opts.Quiet) && rep.Passed && !opts.Details {
		return writePassLine(s.Stdout, rep, opts.Quiet, colorMode)
	}
	if opts.Quiet && !rep.Passed {
		return writeCheckErrors(s.Stdout, rep)
	}
	return printReport(s.Stdout, rep, home, opts.Details, colorMode)
}

// Run executes `dot context` and writes human or JSON output.
func Run(s *app.State, opts Options) error {
	if opts.Quiet && opts.Details {
		return errs.NewUsage("--quiet cannot be combined with --details")
	}
	home, err := s.ResolveHome()
	if err != nil {
		return err
	}
	rep, err := BuildReport(opts.Project, "", opts.Source, home)
	if err != nil {
		return err
	}
	if err := writeContextOutput(s, rep, home, opts); err != nil {
		return err
	}
	if opts.Check && !rep.Passed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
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
		if scope == "local" && rep.Totals[scope].AgentsEstimatedTokens > LocalAgentsWarnTokens {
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
		if _, err := io.WriteString(w, "  "+report.Style(item.Name, "bold", color)+"\n"); err != nil {
			return err
		}
		for _, p := range item.Paths {
			if _, err := io.WriteString(w, "    "+report.DisplayPathInHome(p, home)+"\n"); err != nil {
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
		if _, err := io.WriteString(w, "  "+warn+"\n"); err != nil {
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
		if ac, bc := startupChars(a), startupChars(b); ac != bc {
			return bc - ac
		}
		if a.Scope != b.Scope {
			return strings.Compare(a.Scope, b.Scope)
		}
		return strings.Compare(a.Name, b.Name)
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
			e.Name,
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
		if _, err := fmt.Fprintf(w, "  top %s %s: %s discovery tokens\n", e.Kind, e.Name, report.FormatInt(startupTokens(e))); err != nil {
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
			names[i] = item.Name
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
		warnSuffix = "; " + report.Style("WARN", "warn", color) + " " + strings.Join(parts, ", ")
	}
	_, err := fmt.Fprintf(w, "%s context < %s (%s); subagents < %s (%s)%s\n",
		report.Style("PASS", "pass", color),
		report.FormatInt(ContextTokenLimit), strings.Join(ctxParts, ", "),
		report.FormatInt(SubagentTokenLimit), strings.Join(subParts, ", "),
		warnSuffix,
	)
	return err
}
