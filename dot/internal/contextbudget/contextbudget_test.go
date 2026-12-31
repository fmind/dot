package contextbudget_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/testkit"
)

func writeFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBuildReportUnicodeAndDuplicateDetection(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	src := filepath.Join(home, "src")
	proj := filepath.Join(home, "proj")
	// Use multibyte rune "é" to ensure rune count, not byte count.
	agentsText := "café\n"
	writeFile(t, filepath.Join(src, "dot_agents/AGENTS.md"), agentsText)
	writeFile(t, filepath.Join(src, "skills/alpha/SKILL.md"), "---\nname: alpha\ndescription: Alpha skill.\n---\n# Alpha\n")
	writeFile(t, filepath.Join(src, "dot_agents/supagents/fmind-review-code.md"), "---\nname: fmind-review-code\ndescription: Review code.\n---\n")
	writeFile(t, filepath.Join(proj, "AGENTS.md"), "# Local\n")
	writeFile(t, filepath.Join(proj, ".agents/skills/alpha/SKILL.md"), "---\nname: alpha\ndescription: Duplicate.\n---\n")
	writeFile(t, filepath.Join(proj, ".github/agents/fmind-review-code.agent.md"), "---\nname: fmind-review-code\ndescription: Shadow.\n---\n")

	rep, err := contextbudget.BuildReport(t.Context(), proj, src, home)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Totals["global"].AgentsCharacters != 5 {
		t.Fatalf("agents_characters = %d, want 5 (runes, not 6 bytes)", rep.Totals["global"].AgentsCharacters)
	}
	if rep.Passed || len(rep.Duplicates) != 1 || len(rep.DuplicateSubagents) != 1 {
		t.Fatalf("expected skill and subagent duplicates: %+v", rep)
	}

	var out, errBuf bytes.Buffer
	s := app.New("", true, &out, &errBuf)
	s.Home = home
	err = contextbudget.Run(t.Context(), s, contextbudget.Options{Project: proj, Source: src, Check: true, AsJSON: true, Quiet: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	if errBuf.Len() != 0 {
		t.Fatalf("expected empty stderr on failing --check --json, got %q", errBuf.String())
	}
	var quietDoc contextbudget.Report
	if err := json.Unmarshal(out.Bytes(), &quietDoc); err != nil {
		t.Fatal(err)
	}
	if quietDoc.Passed {
		t.Fatal("expected passed=false in JSON report")
	}
	if len(quietDoc.Entries) != 0 {
		t.Fatalf("expected quiet JSON report to omit entries, got %+v", quietDoc.Entries)
	}

	out.Reset()
	errBuf.Reset()
	err = contextbudget.Run(t.Context(), s, contextbudget.Options{Project: proj, Source: src, Check: true, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 || errBuf.Len() != 0 {
		t.Fatalf("non-quiet check --json = (err=%v, stderr=%q)", err, errBuf.String())
	}
	var defaultDoc contextbudget.Report
	if err := json.Unmarshal(out.Bytes(), &defaultDoc); err != nil {
		t.Fatal(err)
	}
	if len(defaultDoc.Entries) != 0 {
		t.Fatalf("expected default --json report without --details to omit entries, got %+v", defaultDoc.Entries)
	}

	out.Reset()
	errBuf.Reset()
	err = contextbudget.Run(t.Context(), s, contextbudget.Options{Project: proj, Source: src, Check: true, AsJSON: true, Details: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 || errBuf.Len() != 0 {
		t.Fatalf("check --json --details = (err=%v, stderr=%q)", err, errBuf.String())
	}
	var detailsDoc contextbudget.Report
	if err := json.Unmarshal(out.Bytes(), &detailsDoc); err != nil {
		t.Fatal(err)
	}
	if len(detailsDoc.Entries) == 0 {
		t.Fatalf("expected --json --details report to include entries, got %+v", detailsDoc.Entries)
	}
	if diff := cmp.Diff(rep.Entries, detailsDoc.Entries); diff != "" {
		t.Fatalf("entries mismatch (-want +got):\n%s", diff)
	}

	if _, ok := errors.AsType[*errs.UsageError](contextbudget.Run(t.Context(), s, contextbudget.Options{Project: proj, Quiet: true, Details: true})); !ok {
		t.Fatalf("expected usage error for --quiet --details")
	}
}

func TestBuildGlobalReportIgnoresProjectAndHandlesAbsentRoots(t *testing.T) {
	home := t.TempDir()

	// Missing global roots produce zeroed passing report.
	emptyRep, err := contextbudget.BuildGlobalReport(t.Context(), home)
	if err != nil {
		t.Fatalf("BuildGlobalReport empty: %v", err)
	}
	if !emptyRep.Passed || emptyRep.Totals["global"].AgentsFiles != 0 || emptyRep.Totals["global"].Skills != 0 || emptyRep.Totals["global"].Subagents != 0 {
		t.Fatalf("unexpected empty global report: %+v", emptyRep)
	}

	// Put a huge AGENTS.md in cwd to prove BuildGlobalReport never inspects local cwd.
	cwd := t.TempDir()
	writeFile(t, filepath.Join(cwd, "AGENTS.md"), strings.Repeat("x", 25000))
	t.Chdir(cwd)

	writeFile(t, filepath.Join(home, ".agents/AGENTS.md"), "# Global\n")
	writeFile(t, filepath.Join(home, ".agents/skills/demo/SKILL.md"), "---\nname: demo\ndescription: Demo skill.\n---\n# Demo\n")
	rep, err := contextbudget.BuildGlobalReport(t.Context(), home)
	if err != nil {
		t.Fatalf("BuildGlobalReport populated: %v", err)
	}
	if !rep.Passed || rep.Totals["global"].AgentsFiles != 1 || rep.Totals["global"].Skills != 1 {
		t.Fatalf("unexpected global report: %+v", rep)
	}
	if _, hasLocal := rep.Totals["local"]; hasLocal {
		t.Fatalf("BuildGlobalReport must not populate local totals: %+v", rep.Totals)
	}
}

func TestParseFrontmatterRejectsDuplicatesAndNesting(t *testing.T) {
	t.Parallel()

	if _, _, err := contextbudget.ParseFrontmatterNode("---\nname: a\nname: b\n---\n", "x.md"); err == nil {
		t.Fatal("expected duplicate key error")
	}
	deep := "---\na: " + strings.Repeat("[", 100) + strings.Repeat("]", 100) + "\n---\n"
	if _, _, err := contextbudget.ParseFrontmatterNode(deep, "y.md"); err == nil {
		t.Fatal("expected nesting error")
	}
	var block strings.Builder
	block.WriteString("---\n")
	for i := range 70 {
		block.WriteString(strings.Repeat("  ", i))
		block.WriteString("k:\n")
	}
	block.WriteString(strings.Repeat("  ", 70))
	block.WriteString("v: 1\n---\n")
	if _, _, err := contextbudget.ParseFrontmatterNode(block.String(), "block.md"); err == nil {
		t.Fatal("expected block nesting error")
	}
	if _, _, err := contextbudget.ParseFrontmatterNode("---\nname: &n alpha\ndescription: *n\n---\n", "alias.md"); err == nil {
		t.Fatal("expected YAML alias error in frontmatter")
	}
	if _, _, err := contextbudget.ParseFrontmatterNode("---\nname: a\ndescription: ok\n...\nname: b\n---\n", "multi.md"); err == nil {
		t.Fatal("expected multi-document YAML frontmatter error")
	}
	// Quoted scalar containing many '[' characters is valid YAML and must not trip heuristic bracket counting.
	quoted := "---\nname: alpha\ndescription: \"" + strings.Repeat("[", 70) + "\"\n---\n"
	if meta, _, err := contextbudget.ParseFrontmatterMeta(quoted, "quoted.md"); err != nil || meta.Name != "alpha" {
		t.Fatalf("expected quoted brackets frontmatter to pass, got meta=%+v err=%v", meta, err)
	}
}

func TestSubagentPartialsSkippedAndGlobalSkillDedupe(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".agents/skills/demo/SKILL.md"), "---\nname: demo\ndescription: Demo.\n---\n# Demo\n")
	if err := os.MkdirAll(filepath.Join(home, ".agents/skills/nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, ".agents/skills/demo"), filepath.Join(home, ".agents/skills/nested/demo")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(home, ".agents/supagents/_base.md"), "---\nname: _base\n---\npartial\n")
	writeFile(t, filepath.Join(home, ".agents/supagents/rev.md"), "---\nname: rev\ndescription: Reviewer.\n---\nCHILD\n")
	rep, err := contextbudget.BuildGlobalReport(t.Context(), home)
	if err != nil {
		t.Fatalf("BuildGlobalReport: %v", err)
	}
	if !rep.Passed || len(rep.Duplicates) != 0 {
		t.Fatalf("expected symlinked skill deduped in BuildGlobalReport, got passed=%v dups=%+v", rep.Passed, rep.Duplicates)
	}
	if len(rep.Entries) != 2 {
		t.Fatalf("expected deduped Entries (1 skill + 1 subagent), got %d: %+v", len(rep.Entries), rep.Entries)
	}
}

func TestRunTextOutputDetailsAndPassLine(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	src := filepath.Join(home, "src")
	proj := filepath.Join(home, "proj")
	writeFile(t, filepath.Join(src, "dot_agents/AGENTS.md"), "# Global\n")
	writeFile(t, filepath.Join(src, "skills/alpha/SKILL.md"), "---\nname: alpha\ndescription: Alpha skill.\n---\n# Alpha body\n")
	writeFile(t, filepath.Join(src, "dot_agents/supagents/fmind-review-code.md"), "---\nname: fmind-review-code\ndescription: Review code.\n---\n# Reviewer\n")
	writeFile(t, filepath.Join(proj, "AGENTS.md"), "# Local\n")

	var out bytes.Buffer
	s := app.New("", true, &out, &bytes.Buffer{})
	s.Home = home

	if err := contextbudget.Run(t.Context(), s, contextbudget.Options{Project: proj, Source: src}); err != nil {
		t.Fatalf("text summary run failed: %v", err)
	}
	if !strings.Contains(out.String(), "SCOPE") || !strings.Contains(out.String(), "PASS") {
		t.Fatalf("unexpected text summary:\n%s", out.String())
	}

	out.Reset()
	if err := contextbudget.Run(t.Context(), s, contextbudget.Options{Project: proj, Source: src, Details: true}); err != nil {
		t.Fatalf("details run failed: %v", err)
	}
	if !strings.Contains(out.String(), "DISC_TOK") || !strings.Contains(out.String(), "alpha") || !strings.Contains(out.String(), "AGENTS.md") {
		t.Fatalf("unexpected details output (must include AGENTS.md):\n%s", out.String())
	}

	out.Reset()
	if err := contextbudget.Run(t.Context(), s, contextbudget.Options{Project: proj, Source: src, Check: true, Quiet: true}); err != nil {
		t.Fatalf("quiet check pass failed: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("expected silent stdout on quiet check pass, got %q", out.String())
	}

	// Duplicate skill triggers failing text errors under --check --quiet.
	writeFile(t, filepath.Join(proj, ".agents/skills/alpha/SKILL.md"), "---\nname: alpha\ndescription: Dup.\n---\n")
	var failOut bytes.Buffer
	sErr := app.New("", true, &failOut, &bytes.Buffer{})
	sErr.Home = home
	err := contextbudget.Run(t.Context(), sErr, contextbudget.Options{Project: proj, Source: src, Check: true, Quiet: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	if !strings.Contains(failOut.String(), "Duplicate skill names") {
		t.Fatalf("expected check error details on stdout, got %q", failOut.String())
	}
}

func TestWalkCatalogRejectsSymlinkDAGBomb(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	const levels = 15
	for i := range levels {
		dir := filepath.Join(root, "l"+string(rune('a'+i)))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for i := range levels - 1 {
		cur := filepath.Join(root, "l"+string(rune('a'+i)))
		next := filepath.Join(root, "l"+string(rune('a'+i+1)))
		for _, link := range []string{"x", "y"} {
			if err := os.Symlink(next, filepath.Join(cur, link)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := contextbudget.WalkCatalog(t.Context(), filepath.Join(root, "la"), "skill", nil, false, false); err == nil || !strings.Contains(err.Error(), "traversal limit") {
		t.Fatalf("expected traversal limit error for symlink DAG bomb, got %v", err)
	}
}

func TestBuildReportInvalidSourceHintForDotSubdir(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	sub := filepath.Join(root, "dot")
	for _, d := range []string{sub, filepath.Join(root, "skills")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(root, "dot_agents/AGENTS.md"), "# Global\n")
	_, err := contextbudget.BuildReport(t.Context(), root, sub, root)
	coded, ok := errors.AsType[*errs.CodedError](err)
	if !ok || coded.Code != "not_found" || coded.Hint != "Pass --source .. when running with go -C dot." {
		t.Fatalf("got err=%v, want CodedError(not_found) with go -C dot hint", err)
	}
}

func TestCompiledProjectSupagentsNotFlaggedAsDuplicate(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	src := filepath.Join(home, "src")
	proj := filepath.Join(home, "proj")
	writeFile(t, filepath.Join(src, "dot_agents/AGENTS.md"), "# Global\n")
	writeFile(t, filepath.Join(src, "skills/alpha/SKILL.md"), "---\nname: alpha\ndescription: Alpha skill.\n---\n")
	writeFile(t, filepath.Join(src, "dot_agents/supagents/fmind-review-code.md"), "---\nname: fmind-review-code\ndescription: Global reviewer.\n---\n")
	writeFile(t, filepath.Join(proj, "AGENTS.md"), "# Local\n")
	writeFile(t, filepath.Join(proj, ".agents/supagents/pub-review-content.md"), "---\nname: pub-review-content\ndescription: Local reviewer.\n---\n")
	writeFile(t, filepath.Join(proj, ".agents/agents/pub-review-content.md"), "---\nname: pub-review-content\ndescription: Compiled AGY output.\n---\n")
	writeFile(t, filepath.Join(proj, ".github/agents/pub-review-content.agent.md"), "---\nname: pub-review-content\ndescription: Compiled Copilot output.\n---\n")

	rep, err := contextbudget.BuildReport(t.Context(), proj, src, home)
	if err != nil {
		t.Fatalf("BuildReport: %v", err)
	}
	if !rep.Passed || len(rep.DuplicateSubagents) != 0 {
		t.Fatalf("compiled project supagents must not trigger duplicate subagents: passed=%v dups=%+v", rep.Passed, rep.DuplicateSubagents)
	}
}

func TestReportFailureReasons(t *testing.T) {
	t.Parallel()
	rep := contextbudget.Report{
		Budgets: map[string]contextbudget.BudgetStatus{
			"global": {LimitExclusive: 5000, EstimatedTokens: 5000, Passed: false},
			"local":  {LimitExclusive: 5000, EstimatedTokens: 5000, Passed: false},
		},
		SubagentBudgets: map[string]contextbudget.BudgetStatus{
			"global": {LimitExclusive: 2000, EstimatedTokens: 2000, Passed: false},
			"local":  {LimitExclusive: 2000, EstimatedTokens: 2000, Passed: false},
		},
		Duplicates:         []contextbudget.DuplicateItem{{Name: "dup-skill"}},
		DuplicateSubagents: []contextbudget.DuplicateItem{{Name: "dup-sub"}},
	}
	all := rep.FailureReasons()
	wantAll := []string{
		"global context 5000 >= 5000",
		"global subagents 2000 >= 2000",
		"local context 5000 >= 5000",
		"local subagents 2000 >= 2000",
		"1 duplicate skill(s)",
		"1 duplicate subagent(s)",
	}
	if diff := cmp.Diff(wantAll, all); diff != "" {
		t.Fatalf("FailureReasons() mismatch (-want +got):\n%s", diff)
	}
	local := rep.FailureReasons("local")
	wantLocal := []string{
		"context 5000 >= 5000",
		"subagents 2000 >= 2000",
		"1 duplicate skill(s)",
		"1 duplicate subagent(s)",
	}
	if diff := cmp.Diff(wantLocal, local); diff != "" {
		t.Fatalf("FailureReasons(local) mismatch (-want +got):\n%s", diff)
	}
}

func TestRunTextOutputWarningsDuplicatesAndOverBudget(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "src")
	proj := filepath.Join(home, "proj")
	writeFile(t, filepath.Join(src, "dot_agents/AGENTS.md"), "# Global\n")
	writeFile(t, filepath.Join(src, "skills/alpha/SKILL.md"), "---\nname: alpha\ndescription: Alpha skill.\n---\n")
	writeFile(t, filepath.Join(src, "dot_agents/supagents/fmind-review-code.md"), "---\nname: fmind-review-code\ndescription: Review code.\n---\n")
	writeFile(t, filepath.Join(proj, "AGENTS.md"), "# Local\n")

	var out bytes.Buffer
	s := app.New("", true, &out, &bytes.Buffer{})
	s.Home = home

	// Clean pass with --check renders summary table; -q is silent on clean pass.
	if err := contextbudget.Run(t.Context(), s, contextbudget.Options{Project: proj, Source: src, Check: true}); err != nil {
		t.Fatalf("clean --check failed: %v", err)
	}
	if !strings.Contains(out.String(), "SCOPE") || !strings.Contains(out.String(), "PASS") {
		t.Fatalf("expected summary table for --check, got %q", out.String())
	}
	out.Reset()
	if err := contextbudget.Run(t.Context(), s, contextbudget.Options{Project: proj, Source: src, Quiet: true}); err != nil {
		t.Fatalf("clean -q failed: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("expected silent stdout for clean -q, got %q", out.String())
	}

	// Non-blocking AGENTS.md warnings appear in summary text report without failing --check.
	writeFile(t, filepath.Join(src, "dot_agents/AGENTS.md"), strings.Repeat("g", 9000))
	writeFile(t, filepath.Join(proj, "AGENTS.md"), strings.Repeat("l", 5000))
	out.Reset()
	if err := contextbudget.Run(t.Context(), s, contextbudget.Options{Project: proj, Source: src, Check: true}); err != nil {
		t.Fatalf("warn pass --check failed: %v", err)
	}
	for _, want := range []string{"Warnings (non-blocking)", "Global AGENTS.md", "Local AGENTS.md"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("warn pass --check missing %q in %q", want, out.String())
		}
	}

	// Duplicate skill + duplicate subagent + warnings render full sections and top offenders.
	writeFile(t, filepath.Join(proj, ".agents/skills/alpha/SKILL.md"), "---\nname: alpha\ndescription: Dup skill.\n---\n")
	writeFile(t, filepath.Join(proj, ".agents/supagents/fmind-review-code.md"), "---\nname: fmind-review-code\ndescription: Dup subagent.\n---\n")
	out.Reset()
	if err := contextbudget.Run(t.Context(), s, contextbudget.Options{Project: proj, Source: src}); err != nil {
		t.Fatalf("full duplicate/warning report failed: %v", err)
	}
	for _, want := range []string{"Duplicate skill names (FAIL)", "Duplicate subagent names (FAIL)", "Warnings (non-blocking)", "DISC_TOK"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("full text report missing %q in:\n%s", want, out.String())
		}
	}

	// Over-budget context and subagent ceilings fail under --check --quiet with top offender details.
	writeFile(t, filepath.Join(proj, "AGENTS.md"), strings.Repeat("x", 21000))
	writeFile(t, filepath.Join(proj, ".agents/supagents/heavy.md"), "---\nname: heavy\ndescription: "+strings.Repeat("d", 8500)+"\n---\n")
	out.Reset()
	err := contextbudget.Run(t.Context(), s, contextbudget.Options{Project: proj, Source: src, Check: true, Quiet: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("over-budget --check --quiet = %v, want SilentExitError(1)", err)
	}
	for _, want := range []string{"Local context budget exceeded", "top agents", "Local subagent budget exceeded", "top subagent"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("over-budget output missing %q in:\n%s", want, out.String())
		}
	}
}

func TestReadContextInputErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	invalidUTF8 := filepath.Join(dir, "invalid.md")
	if err := os.WriteFile(invalidUTF8, []byte{0xff, 0xfe}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := contextbudget.ReadContextInput(invalidUTF8); err == nil || !strings.Contains(err.Error(), "cannot read context input") {
		t.Fatalf("invalid UTF-8 err = %v, want cannot read context input", err)
	}

	oversized := filepath.Join(dir, "huge.md")
	if err := os.WriteFile(oversized, make([]byte, contextbudget.MaxInputBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := contextbudget.ReadContextInput(oversized); err == nil || !strings.Contains(err.Error(), "exceeds 1 MiB") {
		t.Fatalf("oversized err = %v, want exceeds 1 MiB", err)
	}

	if _, err := contextbudget.ReadContextInput(dir); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("directory err = %v, want not a regular file", err)
	}
}

func TestLocalAgentsLineWarning(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "src")
	proj := filepath.Join(home, "proj")
	// Global AGENTS.md at 90 lines stays clean (line limit applies only to local AGENTS.md).
	writeFile(t, filepath.Join(src, "dot_agents/AGENTS.md"), strings.Repeat("g\n", 90))
	writeFile(t, filepath.Join(src, "skills/alpha/SKILL.md"), "---\nname: alpha\ndescription: Alpha skill.\n---\n")

	// Local AGENTS.md at exactly 50 lines stays warning-free.
	writeFile(t, filepath.Join(proj, "AGENTS.md"), strings.Repeat("a\n", 50))
	rep, err := contextbudget.BuildReport(t.Context(), proj, src, home)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Passed || rep.Totals["local"].AgentsLines != 50 || rep.Totals["global"].AgentsLines != 90 {
		t.Fatalf("50-line local report mismatch: passed=%v localLines=%d globalLines=%d", rep.Passed, rep.Totals["local"].AgentsLines, rep.Totals["global"].AgentsLines)
	}
	if len(rep.Warnings) != 0 {
		t.Fatalf("50-line local AGENTS.md should not warn, got: %v", rep.Warnings)
	}

	// Local AGENTS.md at 51 lines warns without failing --check, even when well below 1,200 tokens.
	writeFile(t, filepath.Join(proj, "AGENTS.md"), strings.Repeat("a\n", 51))
	rep, err = contextbudget.BuildReport(t.Context(), proj, src, home)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Passed || rep.Totals["local"].AgentsLines != 51 {
		t.Fatalf("51-line local report should pass with 51 lines: passed=%v lines=%d", rep.Passed, rep.Totals["local"].AgentsLines)
	}
	if joined := strings.Join(rep.Warnings, "\n"); !strings.Contains(joined, "Local AGENTS.md is 51 lines (> 50 target)") {
		t.Fatalf("expected 51-line warning, got: %v", rep.Warnings)
	}

	var out bytes.Buffer
	s := app.New("", true, &out, &bytes.Buffer{})
	s.Home = home
	if err := contextbudget.Run(t.Context(), s, contextbudget.Options{Project: proj, Source: src, Check: true}); err != nil {
		t.Fatalf("51-line --check should pass with warning, got: %v", err)
	}
	for _, want := range []string{"Warnings (non-blocking)", "Local AGENTS.md is 51 lines (> 50 target)"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("--check output missing %q in %q", want, out.String())
		}
	}

	// Combined startup > 7,000 tokens warns on --check even when global/local AGENTS.md are individually under target.
	combHome := t.TempDir()
	combSrc := filepath.Join(combHome, "src")
	combProj := filepath.Join(combHome, "proj")
	writeFile(t, filepath.Join(combSrc, "dot_agents/AGENTS.md"), strings.Repeat("g", 5600))
	writeFile(t, filepath.Join(combProj, "AGENTS.md"), strings.Repeat("l", 4000))
	for i := range 30 {
		name := fmt.Sprintf("gskill-%02d", i)
		writeFile(t, filepath.Join(combSrc, "skills", name, "SKILL.md"), "---\nname: "+name+"\ndescription: "+strings.Repeat("d", 150)+"\n---\n")
		lname := fmt.Sprintf("lskill-%02d", i)
		writeFile(t, filepath.Join(combProj, ".agents/skills", lname, "SKILL.md"), "---\nname: "+lname+"\ndescription: "+strings.Repeat("d", 150)+"\n---\n")
	}
	for i := range 30 {
		name := fmt.Sprintf("gsub-%02d", i)
		writeFile(t, filepath.Join(combSrc, "dot_agents/supagents", name+".md"), "---\nname: "+name+"\ndescription: "+strings.Repeat("s", 150)+"\n---\n")
		lname := fmt.Sprintf("lsub-%02d", i)
		writeFile(t, filepath.Join(combProj, ".agents/supagents", lname+".md"), "---\nname: "+lname+"\ndescription: "+strings.Repeat("s", 150)+"\n---\n")
	}
	out.Reset()
	sComb := app.New("", true, &out, &bytes.Buffer{})
	sComb.Home = combHome
	if err := contextbudget.Run(t.Context(), sComb, contextbudget.Options{Project: combProj, Source: combSrc, Check: true}); err != nil {
		t.Fatalf("combined startup advisory --check should pass, got: %v", err)
	}
	if !strings.Contains(out.String(), "Combined startup context is ") || !strings.Contains(out.String(), "> 7,000") {
		t.Fatalf("--check output missing combined startup warning in %q", out.String())
	}
}

func TestGlobalAgentsWarnThreshold1500(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "src")
	proj := filepath.Join(home, "proj")
	writeFile(t, filepath.Join(src, "skills/alpha/SKILL.md"), "---\nname: alpha\ndescription: Alpha skill.\n---\n")
	writeFile(t, filepath.Join(proj, "AGENTS.md"), "# Local\n")

	// Exactly 1,500 estimated tokens (6,000 chars) stays warning-free.
	writeFile(t, filepath.Join(src, "dot_agents/AGENTS.md"), strings.Repeat("g", 6000))
	rep, err := contextbudget.BuildReport(t.Context(), proj, src, home)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Warnings) != 0 {
		t.Fatalf("1,500-token global AGENTS.md should not warn, got: %v", rep.Warnings)
	}

	// 1,501 estimated tokens (6,001 chars) emits the advisory warning.
	writeFile(t, filepath.Join(src, "dot_agents/AGENTS.md"), strings.Repeat("g", 6001))
	rep, err = contextbudget.BuildReport(t.Context(), proj, src, home)
	if err != nil {
		t.Fatal(err)
	}
	if joined := strings.Join(rep.Warnings, "\n"); !strings.Contains(joined, "Global AGENTS.md is 1,501 estimated tokens (> 1,500 target)") {
		t.Fatalf("expected 1,501-token global warning, got: %v", rep.Warnings)
	}
}

func TestAgentsInlineIncludeExpansion(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "src")
	proj := filepath.Join(home, "proj")
	writeFile(t, filepath.Join(home, ".agents/skills/alpha/SKILL.md"), "---\nname: alpha\ndescription: Alpha skill.\n---\n")
	writeFile(t, filepath.Join(src, "skills/alpha/SKILL.md"), "---\nname: alpha\ndescription: Alpha skill.\n---\n")

	localCtx := strings.Repeat("x", 2400) + "\n"
	writeFile(t, filepath.Join(home, ".agents/LOCAL.md"), localCtx)

	// Installed global AGENTS.md (~1,200 tokens) includes ~/.agents/LOCAL.md (~600 tokens) -> 1,800 total,
	// yet primary AGENTS.md stays <= 1,500 tokens so no advisory warning fires while hard budgets count both.
	globalAgents := strings.Join([]string{
		"# Global",
		strings.Repeat("g", 4500),
		"Inline code `@[Ignored](~/.agents/LOCAL.md)` and URL @[Docs](https://example.com/a.md).",
		"```markdown",
		"@[Fenced](~/.agents/LOCAL.md)",
		"```",
		"@[Missing](~/.agents/ABSENT.md)",
		"@[Local context](~/.agents/LOCAL.md)",
		"",
	}, "\n")
	writeFile(t, filepath.Join(home, ".agents/AGENTS.md"), globalAgents)
	writeFile(t, filepath.Join(src, "dot_agents/AGENTS.md"), globalAgents)

	// Local AGENTS.md (<50 lines) includes a relative nested DAG with >50 total lines and a cycle back to AGENTS.md.
	writeFile(t, filepath.Join(proj, "AGENTS.md"), "# Local\n@[A](.agents/a.md)\n@[B](.agents/b.md)\n")
	writeFile(t, filepath.Join(proj, ".agents/a.md"), strings.Repeat("aaaa\n", 40)+"@[Shared](shared.md)\n@[Cycle](../AGENTS.md)\n")
	writeFile(t, filepath.Join(proj, ".agents/b.md"), strings.Repeat("bbbb\n", 20)+"@[Shared](shared.md)\n")
	writeFile(t, filepath.Join(proj, ".agents/shared.md"), "ssss\n")

	// Installed mode (source == "") expands confined ~/.agents/LOCAL.md without false primary-file warnings.
	rep, err := contextbudget.BuildReport(t.Context(), proj, "", home)
	if err != nil {
		t.Fatalf("BuildReport installed with inline includes: %v", err)
	}
	wantGlobalChars := len([]rune(globalAgents)) + len([]rune(localCtx))
	if got := rep.Totals["global"].AgentsCharacters; got != wantGlobalChars {
		t.Fatalf("global AgentsCharacters = %d, want %d", got, wantGlobalChars)
	}
	if got := rep.Totals["global"].AgentsFiles; got != 2 {
		t.Fatalf("global AgentsFiles = %d, want 2 (AGENTS.md + LOCAL.md)", got)
	}
	if len(rep.Warnings) != 0 {
		t.Fatalf("primary AGENTS.md under targets should not warn when inline includes push total over target, got: %v", rep.Warnings)
	}
	wantLocalChars := len("# Local\n@[A](.agents/a.md)\n@[B](.agents/b.md)\n") +
		len(strings.Repeat("aaaa\n", 40)+"@[Shared](shared.md)\n@[Cycle](../AGENTS.md)\n") +
		len(strings.Repeat("bbbb\n", 20)+"@[Shared](shared.md)\n") +
		len("ssss\n")
	if got := rep.Totals["local"].AgentsCharacters; got != wantLocalChars {
		t.Fatalf("local AgentsCharacters = %d, want %d", got, wantLocalChars)
	}
	if got := rep.Totals["local"].AgentsFiles; got != 4 {
		t.Fatalf("local AgentsFiles = %d, want 4", got)
	}

	// BuildGlobalReport also includes LOCAL.md and advertises inline includes in Coverage.
	globalRep, err := contextbudget.BuildGlobalReport(t.Context(), home)
	if err != nil {
		t.Fatalf("BuildGlobalReport with inline includes: %v", err)
	}
	if globalRep.Totals["global"].AgentsFiles != 2 || !strings.Contains(globalRep.Coverage, "inline") {
		t.Fatalf("unexpected BuildGlobalReport: files=%d coverage=%q", globalRep.Totals["global"].AgentsFiles, globalRep.Coverage)
	}
	if len(globalRep.Warnings) != 0 {
		t.Fatalf("BuildGlobalReport should not warn when primary AGENTS.md <= 1,500 tokens, got: %v", globalRep.Warnings)
	}

	// --source mode skips ~/ host includes so checkout reports stay host-independent.
	srcRep, err := contextbudget.BuildReport(t.Context(), proj, src, home)
	if err != nil {
		t.Fatalf("BuildReport --source with ~/ directive: %v", err)
	}
	if got := srcRep.Totals["global"].AgentsFiles; got != 1 {
		t.Fatalf("--source must skip ~/ host includes, got AgentsFiles=%d", got)
	}
	if got := srcRep.Totals["global"].AgentsCharacters; got != len([]rune(globalAgents)) {
		t.Fatalf("--source global AgentsCharacters = %d, want %d", got, len([]rune(globalAgents)))
	}

	// Code-only directive must not pull LOCAL.md when no live directive exists.
	writeFile(t, filepath.Join(home, ".agents/AGENTS.md"), "# Global\n`@[Code](~/.agents/LOCAL.md)`\n```\n@[Fence](~/.agents/LOCAL.md)\n```\n")
	codeOnlyRep, err := contextbudget.BuildReport(t.Context(), proj, "", home)
	if err != nil {
		t.Fatalf("BuildReport code-only directives: %v", err)
	}
	if got := codeOnlyRep.Totals["global"].AgentsFiles; got != 1 {
		t.Fatalf("code-only directives should not expand includes, got AgentsFiles=%d", got)
	}

	// Broken symlink include target inside ~/.agents fails closed.
	brokenLink := filepath.Join(home, ".agents/BROKEN.md")
	if err := os.Symlink(filepath.Join(home, ".agents/nonexistent.md"), brokenLink); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(home, ".agents/AGENTS.md"), "# Global\n@[Broken](~/.agents/BROKEN.md)\n")
	if _, err := contextbudget.BuildReport(t.Context(), proj, "", home); err == nil {
		t.Fatal("expected error for broken symlink include target")
	}

	// Include chains exceeding max depth fail closed.
	depthProj := filepath.Join(home, "depth")
	writeFile(t, filepath.Join(depthProj, "AGENTS.md"), "@[D1](d1.md)\n")
	for i := 1; i <= 10; i++ {
		next := fmt.Sprintf("@[D%d](d%d.md)\n", i+1, i+1)
		if i == 10 {
			next = "leaf\n"
		}
		writeFile(t, filepath.Join(depthProj, fmt.Sprintf("d%d.md", i)), next)
	}
	writeFile(t, filepath.Join(home, ".agents/AGENTS.md"), "# Global\n")
	if _, err := contextbudget.BuildReport(t.Context(), depthProj, "", home); err == nil || !strings.Contains(err.Error(), "include depth") {
		t.Fatalf("expected include depth error, got %v", err)
	}
}

func TestAgentsInlineIncludeConfinement(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	outside := filepath.Join(home, "secret.md")
	writeFile(t, outside, "top-secret-host-data\n")
	writeFile(t, filepath.Join(home, ".agents/AGENTS.md"), "# Global\n")
	writeFile(t, filepath.Join(home, ".agents/skills/alpha/SKILL.md"), "---\nname: alpha\ndescription: Alpha skill.\n---\n")

	// Local scope rejects ~/, absolute paths, ../ traversal (existing or absent), and escaping symlinks.
	for _, tc := range []struct {
		name      string
		directive string
		setup     func(proj string)
	}{
		{name: "home_relative", directive: "@[Home](~/.agents/LOCAL.md)"},
		{name: "absolute_existing", directive: "@[Abs](" + outside + ")"},
		{name: "absolute_absent", directive: "@[AbsMissing](" + filepath.Join(home, "absent.md") + ")"},
		{name: "dotdot_existing", directive: "@[Up](../secret.md)"},
		{name: "dotdot_absent", directive: "@[UpMissing](../nonexistent-secret.md)"},
		{
			name:      "symlink_escape",
			directive: "@[Link](.agents/leak.md)",
			setup: func(proj string) {
				if err := os.MkdirAll(filepath.Join(proj, ".agents"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, filepath.Join(proj, ".agents/leak.md")); err != nil {
					t.Fatal(err)
				}
			},
		},
	} {
		t.Run("local_"+tc.name, func(t *testing.T) {
			t.Parallel()
			proj := filepath.Join(home, "proj-"+tc.name)
			writeFile(t, filepath.Join(proj, "AGENTS.md"), "# Untrusted\n"+tc.directive+"\n")
			if tc.setup != nil {
				tc.setup(proj)
			}
			if _, err := contextbudget.BuildReport(t.Context(), proj, "", home); err == nil {
				t.Fatalf("expected confinement error for %s (%s)", tc.name, tc.directive)
			}
		})
	}

	// Global scope rejects includes escaping ~/.agents (both ~/ outside .agents and ../).
	for _, tc := range []struct {
		name      string
		directive string
	}{
		{name: "home_outside_agents", directive: "@[Leak](~/secret.md)"},
		{name: "home_outside_absent", directive: "@[LeakMissing](~/no-such-secret.md)"},
		{name: "dotdot_outside_agents", directive: "@[Up](../secret.md)"},
	} {
		t.Run("global_"+tc.name, func(t *testing.T) {
			t.Parallel()
			gHome := t.TempDir()
			writeFile(t, filepath.Join(gHome, "secret.md"), "secret\n")
			writeFile(t, filepath.Join(gHome, ".agents/AGENTS.md"), "# Global\n"+tc.directive+"\n")
			if _, err := contextbudget.BuildGlobalReport(t.Context(), gHome); err == nil {
				t.Fatalf("expected global confinement error for %s (%s)", tc.name, tc.directive)
			}
		})
	}

	// --source mode still rejects ~/ includes that escape ~/.agents so source checks match installed apply.
	for _, tc := range []struct {
		name      string
		directive string
	}{
		{name: "home_outside_agents", directive: "@[Leak](~/secret.md)"},
		{name: "home_dotdot_escape", directive: "@[Escape](~/.agents/../secret.md)"},
	} {
		t.Run("source_"+tc.name, func(t *testing.T) {
			t.Parallel()
			src := filepath.Join(t.TempDir(), "src")
			proj := filepath.Join(t.TempDir(), "proj")
			writeFile(t, filepath.Join(src, "dot_agents/AGENTS.md"), "# Global\n"+tc.directive+"\n")
			writeFile(t, filepath.Join(src, "skills/alpha/SKILL.md"), "---\nname: alpha\ndescription: Alpha skill.\n---\n")
			writeFile(t, filepath.Join(proj, "AGENTS.md"), "# Local\n")
			if _, err := contextbudget.BuildReport(t.Context(), proj, src, home); err == nil {
				t.Fatalf("expected --source confinement error for %s (%s)", tc.name, tc.directive)
			}
		})
	}
}

func TestAgentsInlineIncludeTTYCellWarnMatchesPrimary(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")

	home := t.TempDir()
	proj := filepath.Join(home, "proj")
	writeFile(t, filepath.Join(home, ".agents/skills/alpha/SKILL.md"), "---\nname: alpha\ndescription: Alpha skill.\n---\n")
	writeFile(t, filepath.Join(home, ".agents/AGENTS.md"), strings.Repeat("g", 4500)+"\n@[Local](~/.agents/LOCAL.md)\n")
	writeFile(t, filepath.Join(home, ".agents/LOCAL.md"), strings.Repeat("x", 2400)+"\n")
	writeFile(t, filepath.Join(proj, "AGENTS.md"), "# Local\n@[Extra](.agents/extra.md)\n")
	writeFile(t, filepath.Join(proj, ".agents/extra.md"), strings.Repeat("line\n", 60))

	var out testkit.TTYBuffer
	s := app.New("", false, &out, &bytes.Buffer{})
	s.Home = home
	if err := contextbudget.Run(t.Context(), s, contextbudget.Options{Project: proj}); err != nil {
		t.Fatalf("contextbudget.Run: %v", err)
	}
	if strings.Contains(out.String(), "\x1b[1;33m") {
		t.Fatalf("TTY output highlighted AGENTS cell yellow when primary AGENTS.md is within targets:\n%q", out.String())
	}

	// Primary AGENTS.md exceeding target still highlights yellow and emits a warning.
	writeFile(t, filepath.Join(home, ".agents/AGENTS.md"), strings.Repeat("g", 6004)+"\n")
	out.Reset()
	if err := contextbudget.Run(t.Context(), s, contextbudget.Options{Project: proj}); err != nil {
		t.Fatalf("contextbudget.Run over target: %v", err)
	}
	if !strings.Contains(out.String(), "\x1b[1;33m") {
		t.Fatalf("expected TTY warn highlight when primary global AGENTS.md exceeds target:\n%q", out.String())
	}
}
