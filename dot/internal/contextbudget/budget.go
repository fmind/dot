// Package contextbudget measures startup token budgets and duplicate names for AGENTS.md, skills, and subagents.
package contextbudget

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
)

// Discovery budget ceilings and warning thresholds.
const (
	ContextTokenLimit         = 5000
	GlobalAgentsWarnTokens    = 2200
	LocalAgentsWarnTokens     = 1200
	LocalAgentsWarnLines      = 50
	CombinedStartupWarnTokens = 7000
	SubagentTokenLimit        = 2000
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
	AgentsLines                         int `json:"agents_lines"`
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
			t.AgentsLines += e.Lines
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
func LoadGlobalScope(ctx context.Context, globalRoot, source, home string) (GlobalScope, error) {
	globalAgents, globalSkills, globalSubagents, err := resolveGlobalRoots(globalRoot, source, home)
	if err != nil {
		return GlobalScope{}, err
	}
	entries, err := scopeEntries(ctx, globalAgents, globalSkills, globalSubagents, "global")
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
func BuildReport(ctx context.Context, project, globalRoot, source, home string) (Report, error) {
	global, err := LoadGlobalScope(ctx, globalRoot, source, home)
	if err != nil {
		return Report{}, err
	}
	return BuildReportWithGlobal(ctx, project, global, home)
}

func assembleReport(
	coverage string,
	roots map[string]RootPaths,
	totals map[string]ScopeTotals,
	dups, dupSubs []DuplicateItem,
	entries []Entry,
) Report {
	budgets := make(map[string]BudgetStatus, len(roots))
	subBudgets := make(map[string]BudgetStatus, len(roots))
	passed := len(dups) == 0 && len(dupSubs) == 0
	for sc := range roots {
		b := makeBudget(totals[sc].ContextEstimatedTokens, ContextTokenLimit)
		sb := makeBudget(totals[sc].SubagentIndexEstimatedTokens, SubagentTokenLimit)
		budgets[sc] = b
		subBudgets[sc] = sb
		passed = passed && b.Passed && sb.Passed
	}
	warnings := []string{}
	if g := totals["global"].AgentsEstimatedTokens; g > GlobalAgentsWarnTokens {
		warnings = append(warnings, fmt.Sprintf("Global AGENTS.md is %s estimated tokens (> %s target); move channel craft or tool workflows into skills/.", report.FormatInt(g), report.FormatInt(GlobalAgentsWarnTokens)))
	}
	if l := totals["local"].AgentsEstimatedTokens; l > LocalAgentsWarnTokens {
		warnings = append(warnings, fmt.Sprintf("Local AGENTS.md is %s estimated tokens (> %s target); move procedures to .agents/skills/ and user guides to docs/.", report.FormatInt(l), report.FormatInt(LocalAgentsWarnTokens)))
	}
	if lines := totals["local"].AgentsLines; lines > LocalAgentsWarnLines {
		warnings = append(warnings, fmt.Sprintf("Local AGENTS.md is %s lines (> %s target); keep project instructions concise and move procedures to .agents/skills/.", report.FormatInt(lines), report.FormatInt(LocalAgentsWarnLines)))
	}
	if c := totals["combined"].StartupEstimatedTokens; c > CombinedStartupWarnTokens {
		warnings = append(warnings, fmt.Sprintf("Combined startup context is %s estimated tokens (> %s advisory target); trim global or local AGENTS.md, skills, or subagent descriptions.", report.FormatInt(c), report.FormatInt(CombinedStartupWarnTokens)))
	}
	return Report{
		Measurement:        "ceil(characters / 4); portable estimate, not host tokenization or billing",
		Coverage:           coverage,
		Roots:              roots,
		Totals:             totals,
		Budgets:            budgets,
		SubagentBudgets:    subBudgets,
		Passed:             passed,
		Duplicates:         dups,
		DuplicateSubagents: dupSubs,
		Warnings:           warnings,
		Entries:            entries,
	}
}

// BuildReportWithGlobal computes discovery token budgets and duplicates reusing a preloaded GlobalScope.
func BuildReportWithGlobal(ctx context.Context, project string, global GlobalScope, home string) (Report, error) {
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

	localEntries, err := scopeEntries(ctx, localAgents, localSkills, localSubagents, "local")
	if err != nil {
		return Report{}, err
	}
	allEntries := make([]Entry, 0, len(globalEntries)+len(localEntries))
	allEntries = append(allEntries, globalEntries...)
	allEntries = append(allEntries, localEntries...)
	combined := dedupeEntries(allEntries)
	dups := duplicateEntries(combined, "skill")
	dupSubs, err := duplicateSubagents(ctx, proj, combined)
	if err != nil {
		return Report{}, err
	}
	totals := map[string]ScopeTotals{
		"global":   computeTotals(dedupeEntries(globalEntries)),
		"local":    computeTotals(dedupeEntries(localEntries)),
		"combined": computeTotals(combined),
	}
	roots := map[string]RootPaths{
		"global": {Agents: globalAgents, Skills: globalSkills, Subagents: globalSubagents},
		"local":  {Agents: localAgents, Skills: localSkills, Subagents: localSubagents},
	}
	return assembleReport(
		"Shared roots only; excludes host/plugin catalogs, ancestor/nested instructions and references. Combined counts identical resolved files once; distinct same-name skills or subagents both count and fail --check.",
		roots,
		totals,
		dups,
		dupSubs,
		combined,
	), nil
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
func BuildGlobalReport(ctx context.Context, home string) (Report, error) {
	global, err := LoadGlobalScope(ctx, "", "", home)
	if err != nil {
		return Report{}, err
	}
	unique := dedupeEntries(global.Entries)
	return assembleReport(
		"Global shared roots only (~/.agents).",
		map[string]RootPaths{
			"global": {Agents: global.Agents, Skills: global.Skills, Subagents: global.Subagents},
		},
		map[string]ScopeTotals{
			"global": computeTotals(unique),
		},
		duplicateEntries(unique, "skill"),
		duplicateEntries(unique, "subagent"),
		unique,
	), nil
}

// Run executes `dot context` and writes human or JSON output.
func Run(ctx context.Context, s *app.State, opts Options) error {
	if opts.Quiet && opts.Details {
		return errs.NewUsage("--quiet cannot be combined with --details")
	}
	home, err := s.ResolveHome()
	if err != nil {
		return err
	}
	rep, err := BuildReport(ctx, opts.Project, "", opts.Source, home)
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
