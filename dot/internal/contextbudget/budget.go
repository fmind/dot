package contextbudget

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/state"
)

// Schema is the versioned JSON schema identifier for `dot context --json`.
const Schema = "dot.context/v6"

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
	AgentsFiles                       int `json:"agents_files"`
	Skills                            int `json:"skills"`
	Subagents                         int `json:"subagents"`
	AgentsCharacters                  int `json:"agents_characters"`
	AgentsEstimatedTokens             int `json:"agents_estimated_tokens"`
	SkillIndexCharacters              int `json:"skill_index_characters"`
	SkillIndexEstimatedTokens         int `json:"skill_index_estimated_tokens"`
	SubagentIndexCharacters           int `json:"subagent_index_characters"`
	SubagentIndexEstimatedTokens      int `json:"subagent_index_estimated_tokens"`
	ContextEstimatedTokens            int `json:"context_estimated_tokens"`
	StartupEstimatedTokens            int `json:"startup_estimated_tokens"`
	OnDemandSkillFileEstimatedTokens  int `json:"on_demand_skill_file_estimated_tokens"`
	OnDemandSubagentFileEstimatedToks int `json:"on_demand_subagent_file_estimated_tokens"`
}

// BudgetStatus reports headroom against one exclusive token ceiling.
type BudgetStatus struct {
	LimitExclusive  int  `json:"limit_exclusive"`
	EstimatedTokens int  `json:"estimated_tokens"`
	Remaining       int  `json:"remaining"`
	Passed          bool `json:"passed"`
}

// Report is the full `dot.context/v6` report.
type Report struct {
	Schema             string                  `json:"schema"`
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
	Entries            []Entry                 `json:"entries"`
}

type quietReport struct {
	Schema             string                  `json:"schema"`
	Passed             bool                    `json:"passed"`
	Budgets            map[string]BudgetStatus `json:"budgets"`
	SubagentBudgets    map[string]BudgetStatus `json:"subagent_budgets"`
	Duplicates         []DuplicateItem         `json:"duplicates"`
	DuplicateSubagents []DuplicateItem         `json:"duplicate_subagents"`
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
	t.OnDemandSubagentFileEstimatedToks = EstimatedTokens(subagentBody)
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
	expanded := config.ExpandPath(raw, home)
	abs, err := filepath.Abs(expanded)
	if err != nil {
		return "", errs.New(errs.CodeRuntime, "invalid path "+raw+": "+err.Error())
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return abs, nil
		}
		return "", errs.New(errs.CodeRuntime, "invalid path "+raw+": "+err.Error())
	}
	return resolved, nil
}

// BuildReport computes discovery token budgets and duplicate names across global and project scopes.
func BuildReport(project, globalRoot, source, home string) (Report, error) {
	if project == "" {
		project = "."
	}
	proj, err := resolveRoot(project, home)
	if err != nil {
		return Report{}, err
	}
	if !isDirFollowing(proj) {
		return Report{}, errs.New(errs.CodeRuntime, "project directory does not exist: "+proj)
	}
	var globalAgents, globalSkills, globalSubagents string
	if source != "" {
		src, err := resolveRoot(source, home)
		if err != nil {
			return Report{}, err
		}
		info, aErr := os.Stat(filepath.Join(src, "dot_agents", "AGENTS.md"))
		if !isDirFollowing(filepath.Join(src, "skills")) || aErr != nil || !info.Mode().IsRegular() {
			return Report{}, errs.New(errs.CodeRuntime, "invalid dot source: "+src+"; expected skills/ and dot_agents/AGENTS.md")
		}
		globalAgents = filepath.Join(src, "dot_agents", "AGENTS.md")
		globalSkills = filepath.Join(src, "skills")
		globalSubagents = filepath.Join(src, "dot_agents", "supagents")
	} else {
		if globalRoot == "" {
			globalRoot = "~/.agents"
		}
		root, err := resolveRoot(globalRoot, home)
		if err != nil {
			return Report{}, err
		}
		globalAgents = filepath.Join(root, "AGENTS.md")
		globalSkills = filepath.Join(root, "skills")
		globalSubagents = filepath.Join(root, "supagents")
	}
	localAgents := filepath.Join(proj, "AGENTS.md")
	localSkills := filepath.Join(proj, ".agents", "skills")
	localSubagents := filepath.Join(proj, ".agents", "supagents")

	globalEntries, err := scopeEntries(globalAgents, globalSkills, globalSubagents, "global")
	if err != nil {
		return Report{}, err
	}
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
		Schema:      Schema,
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

// Run executes `dot context` and writes human or JSON output.
func Run(s *state.State, opts Options) error {
	if opts.Quiet && opts.Details {
		return errs.NewUsage("--quiet cannot be combined with --details")
	}
	rep, err := BuildReport(opts.Project, "", opts.Source, s.HomeDir())
	if err != nil {
		return err
	}
	if opts.AsJSON {
		var payload any = rep
		if opts.Quiet {
			payload = quietReport{
				Schema:             rep.Schema,
				Passed:             rep.Passed,
				Budgets:            rep.Budgets,
				SubagentBudgets:    rep.SubagentBudgets,
				Duplicates:         rep.Duplicates,
				DuplicateSubagents: rep.DuplicateSubagents,
			}
		}
		if err := report.WriteJSON(s.Stdout, payload); err != nil {
			return err
		}
		if opts.Check && !rep.Passed {
			writeCheckErrors(s.Stderr, rep)
		}
	} else if (opts.Check || opts.Quiet) && rep.Passed && !opts.Details {
		if err := writePassLine(s.Stdout, rep, opts.Quiet, s.NoColor); err != nil {
			return err
		}
	} else if opts.Quiet && !rep.Passed {
		writeCheckErrors(s.Stdout, rep)
	} else {
		if err := printReport(s.Stdout, rep, opts.Details, s.NoColor); err != nil {
			return err
		}
	}
	if opts.Check && !rep.Passed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

func printReport(w io.Writer, rep Report, details, noColor bool) error {
	scopes := []string{"global", "local", "combined"}
	if err := writeBudgetSummaryTable(w, rep, scopes, noColor); err != nil {
		return err
	}
	writeDuplicateSections(w, rep, report.UseColor(w, noColor))
	if details {
		return writeOnDemandDetails(w, rep, scopes, noColor)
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
	return report.WriteTable(w, []string{"SCOPE", "AGENTS", "SKILLS", "CONTEXT", "LEFT", "SUBAGENTS", "SUBLEFT", "STARTUP", "STATUS"}, rows, report.TableOptions{
		RightCols: []int{1, 2, 3, 4, 5, 6, 7},
		NoColor:   noColor,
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

func writeDuplicateSections(w io.Writer, rep Report, color bool) {
	dupSections := []struct {
		title    string
		items    []DuplicateItem
		guidance string
	}{
		{"Duplicate skill names (FAIL)", rep.Duplicates, DuplicateGuidance},
		{"Duplicate subagent names (FAIL)", rep.DuplicateSubagents, DuplicateSubagentGuidance},
	}
	for _, sec := range dupSections {
		if len(sec.items) == 0 {
			continue
		}
		_, _ = io.WriteString(w, "\n"+report.Style(sec.title, "fail", color)+"\n")
		for _, item := range sec.items {
			_, _ = io.WriteString(w, "  "+report.Style(item.Name, "bold", color)+"\n")
			for _, p := range item.Paths {
				_, _ = io.WriteString(w, "    "+report.DisplayPath(p)+"\n")
			}
		}
		_, _ = io.WriteString(w, sec.guidance+"\n")
	}
	if len(rep.Warnings) > 0 {
		_, _ = io.WriteString(w, "\n"+report.Style("Warnings (non-blocking)", "warn", color)+"\n")
		for _, warn := range rep.Warnings {
			_, _ = io.WriteString(w, "  "+warn+"\n")
		}
	}
}

func writeOnDemandDetails(w io.Writer, rep Report, scopes []string, noColor bool) error {
	_, _ = io.WriteString(w, "\n")
	onDemand := make([][]string, 0, len(scopes))
	for _, sc := range scopes {
		t := rep.Totals[sc]
		onDemand = append(onDemand, []string{
			sc,
			report.FormatInt(t.Skills),
			report.FormatInt(t.OnDemandSkillFileEstimatedTokens),
			report.FormatInt(t.Subagents),
			report.FormatInt(t.OnDemandSubagentFileEstimatedToks),
		})
	}
	if err := report.WriteTable(w, []string{"ON-DEMAND", "SKILLS", "SKILL_TOK", "SUBAGENTS", "SUB_TOK"}, onDemand, report.TableOptions{
		RightCols: []int{1, 2, 3, 4},
		NoColor:   noColor,
		CellStyle: func(r, c int, _ string) string {
			if c == 0 || onDemand[r][0] == "combined" {
				return "bold"
			}
			return ""
		},
	}); err != nil {
		return err
	}
	_, _ = io.WriteString(w, "\n")
	var sources [][]string
	for _, sc := range []string{"global", "local"} {
		rp := rep.Roots[sc]
		sources = append(sources,
			[]string{sc, "AGENTS.md", report.DisplayPath(rp.Agents)},
			[]string{sc, "skills", report.DisplayPath(rp.Skills)},
			[]string{sc, "subagents", report.DisplayPath(rp.Subagents)},
		)
	}
	if err := report.WriteTable(w, []string{"SCOPE", "KIND", "PATH"}, sources, report.TableOptions{
		NoColor: noColor,
		CellStyle: func(_, c int, _ string) string {
			if c == 0 {
				return "bold"
			}
			if c == 2 {
				return "dim"
			}
			return ""
		},
	}); err != nil {
		return err
	}
	return writeTopOffenders(w, rep, 0, noColor)
}

func topDiscoveryEntries(rep Report, scope, kind string, limit int) []Entry {
	var items []Entry
	for _, e := range rep.Entries {
		if (scope == "" || e.Scope == scope) && (kind == "" || e.Kind == kind) && e.DiscoveryCharacters > 0 {
			items = append(items, e)
		}
	}
	slices.SortFunc(items, func(a, b Entry) int {
		if a.DiscoveryCharacters != b.DiscoveryCharacters {
			return b.DiscoveryCharacters - a.DiscoveryCharacters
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

func writeTopOffenders(w io.Writer, rep Report, limit int, noColor bool) error {
	items := topDiscoveryEntries(rep, "", "", limit)
	if len(items) == 0 {
		return nil
	}
	_, _ = io.WriteString(w, "\n")
	rows := make([][]string, 0, len(items))
	for _, e := range items {
		rows = append(rows, []string{
			e.Scope,
			e.Kind,
			e.Name,
			report.FormatInt(e.DiscoveryEstimatedTokens),
			report.FormatInt(e.EstimatedTokens),
		})
	}
	return report.WriteTable(w, []string{"TOP SCOPE", "KIND", "NAME", "DISC_TOK", "BODY_TOK"}, rows, report.TableOptions{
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

func writeCheckErrors(w io.Writer, rep Report) {
	for _, sc := range []string{"global", "local"} {
		if b := rep.Budgets[sc]; !b.Passed {
			_, _ = fmt.Fprintf(w, "%s context budget exceeded: %s >= %s estimated tokens; trim AGENTS.md or skill descriptions.\n",
				capitalize(sc), report.FormatInt(b.EstimatedTokens), report.FormatInt(b.LimitExclusive))
			for _, e := range topDiscoveryEntries(rep, sc, "skill", 5) {
				_, _ = fmt.Fprintf(w, "  top skill %s: %s discovery tokens\n", e.Name, report.FormatInt(e.DiscoveryEstimatedTokens))
			}
		}
	}
	for _, sc := range []string{"global", "local"} {
		if b := rep.SubagentBudgets[sc]; !b.Passed {
			_, _ = fmt.Fprintf(w, "%s subagent budget exceeded: %s >= %s estimated tokens; trim subagent descriptions.\n",
				capitalize(sc), report.FormatInt(b.EstimatedTokens), report.FormatInt(b.LimitExclusive))
			for _, e := range topDiscoveryEntries(rep, sc, "subagent", 5) {
				_, _ = fmt.Fprintf(w, "  top subagent %s: %s discovery tokens\n", e.Name, report.FormatInt(e.DiscoveryEstimatedTokens))
			}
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
		_, _ = fmt.Fprintf(w, "Duplicate %s names: %s. %s\n", sec.label, strings.Join(names, ", "), sec.guidance)
	}
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func writePassLine(w io.Writer, rep Report, quiet, noColor bool) error {
	ctxParts := []string{
		"global " + report.FormatInt(rep.Budgets["global"].EstimatedTokens),
		"local " + report.FormatInt(rep.Budgets["local"].EstimatedTokens),
	}
	subParts := []string{
		"global " + report.FormatInt(rep.SubagentBudgets["global"].EstimatedTokens),
		"local " + report.FormatInt(rep.SubagentBudgets["local"].EstimatedTokens),
	}
	color := report.UseColor(w, noColor)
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
