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
	GlobalAgentsWarnTokens    = 1500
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

func sourceNotFoundError(msg, source string) error {
	hint := "Pass --source <dir> pointing to the fmind/dot repository root."
	abs := source
	if resolved, err := filepath.Abs(source); err == nil {
		abs = resolved
	}
	if filepath.Base(abs) == "dot" && isValidContextSource(filepath.Dir(abs)) {
		hint = "Pass --source .. when running with go -C dot."
	}
	return errs.NewNotFound(msg, hint)
}

func resolveGlobalRoots(source, home string) (agents, skills, subagents string, err error) {
	if source != "" {
		src, err := resolveRoot(source, home)
		if err != nil {
			return "", "", "", err
		}
		if !isValidContextSource(src) {
			return "", "", "", sourceNotFoundError("invalid dot source: "+src+"; expected skills/ and dot_agents/AGENTS.md", src)
		}
		return filepath.Join(src, "dot_agents", "AGENTS.md"), filepath.Join(src, "skills"), filepath.Join(src, "dot_agents", "supagents"), nil
	}
	root, err := resolveRoot("~/.agents", home)
	if err != nil {
		return "", "", "", err
	}
	return filepath.Join(root, "AGENTS.md"), filepath.Join(root, "skills"), filepath.Join(root, "supagents"), nil
}

type primaryAgentsStats struct {
	lines           int
	estimatedTokens int
}

func primaryAgentsFor(entries []Entry, agentsPath string) primaryAgentsStats {
	if agentsPath == "" {
		return primaryAgentsStats{}
	}
	want := fsx.EvalReal(agentsPath)
	for _, e := range entries {
		if e.Kind == "agents" && fsx.EvalReal(e.Path) == want {
			return primaryAgentsStats{
				lines:           e.Lines,
				estimatedTokens: EstimatedTokens(e.Characters),
			}
		}
	}
	return primaryAgentsStats{}
}

func assembleReport(
	coverage string,
	roots map[string]RootPaths,
	totals map[string]ScopeTotals,
	primary map[string]primaryAgentsStats,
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
	if g := primary["global"].estimatedTokens; g > GlobalAgentsWarnTokens {
		warnings = append(warnings, fmt.Sprintf("Global AGENTS.md is %s estimated tokens (> %s target); move channel craft or tool workflows into skills/.", report.FormatInt(g), report.FormatInt(GlobalAgentsWarnTokens)))
	}
	if l := primary["local"].estimatedTokens; l > LocalAgentsWarnTokens {
		warnings = append(warnings, fmt.Sprintf("Local AGENTS.md is %s estimated tokens (> %s target); move procedures to .agents/skills/ and user guides to docs/.", report.FormatInt(l), report.FormatInt(LocalAgentsWarnTokens)))
	}
	if lines := primary["local"].lines; lines > LocalAgentsWarnLines {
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

// BuildReport computes discovery token budgets and duplicate names across global and project scopes.
func BuildReport(ctx context.Context, project, source, home string) (Report, error) {
	globalAgents, globalSkills, globalSubagents, err := resolveGlobalRoots(source, home)
	if err != nil {
		return Report{}, err
	}
	globalEntries, err := scopeEntries(ctx, globalAgents, globalSkills, globalSubagents, "global", home, filepath.Dir(globalAgents), source != "")
	if err != nil {
		return Report{}, err
	}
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
	localAgents := filepath.Join(proj, "AGENTS.md")
	localSkills := filepath.Join(proj, ".agents", "skills")
	localSubagents := filepath.Join(proj, ".agents", "supagents")

	localEntries, err := scopeEntries(ctx, localAgents, localSkills, localSubagents, "local", home, proj, false)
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
	globalUnique := dedupeEntries(globalEntries)
	localUnique := dedupeEntries(localEntries)
	totals := map[string]ScopeTotals{
		"global":   computeTotals(globalUnique),
		"local":    computeTotals(localUnique),
		"combined": computeTotals(combined),
	}
	primary := map[string]primaryAgentsStats{
		"global": primaryAgentsFor(globalUnique, globalAgents),
		"local":  primaryAgentsFor(localUnique, localAgents),
	}
	roots := map[string]RootPaths{
		"global": {Agents: globalAgents, Skills: globalSkills, Subagents: globalSubagents},
		"local":  {Agents: localAgents, Skills: localSkills, Subagents: localSubagents},
	}
	return assembleReport(
		"Shared roots and present confined inline @[label](path) includes (skipping host ~/ includes under --source); excludes host/plugin catalogs, ancestor/nested instructions and references. Combined counts identical resolved files once; distinct same-name skills or subagents both count and fail --check.",
		roots,
		totals,
		primary,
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
	globalAgents, globalSkills, globalSubagents, err := resolveGlobalRoots("", home)
	if err != nil {
		return Report{}, err
	}
	entries, err := scopeEntries(ctx, globalAgents, globalSkills, globalSubagents, "global", home, filepath.Dir(globalAgents), false)
	if err != nil {
		return Report{}, err
	}
	unique := dedupeEntries(entries)
	return assembleReport(
		"Global shared roots (~/.agents) and present confined inline @[label](path) includes.",
		map[string]RootPaths{
			"global": {Agents: globalAgents, Skills: globalSkills, Subagents: globalSubagents},
		},
		map[string]ScopeTotals{
			"global": computeTotals(unique),
		},
		map[string]primaryAgentsStats{
			"global": primaryAgentsFor(unique, globalAgents),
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
	rep, err := BuildReport(ctx, opts.Project, opts.Source, home)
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
