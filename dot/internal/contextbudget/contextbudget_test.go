package contextbudget_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/errs"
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

	rep, err := contextbudget.BuildReport(t.Context(), proj, "", src, home)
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
	s := app.New("", true, strings.NewReader(""), &out, &errBuf)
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

func TestSubagentExtendsExpansionAndGlobalDedupe(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".agents/skills/demo/SKILL.md"), "---\nname: demo\ndescription: Demo.\n---\n# Demo\n")
	if err := os.MkdirAll(filepath.Join(home, ".agents/skills/nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, ".agents/skills/demo"), filepath.Join(home, ".agents/skills/nested/demo")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(home, ".agents/supagents/_base.md"), "---\nname: _base\n---\nHEADER "+strings.Repeat("b", 400)+"\n{{BODY}}\nFOOTER\n")
	writeFile(t, filepath.Join(home, ".agents/supagents/rev.md"), "---\nextends: _base\nname: rev\ndescription: Reviewer.\n---\nCHILD\n")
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
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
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
	sErr := app.New("", true, strings.NewReader(""), &failOut, &bytes.Buffer{})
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
	_, err := contextbudget.BuildReport(t.Context(), root, "", sub, root)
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

	rep, err := contextbudget.BuildReport(t.Context(), proj, "", src, home)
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

func TestRunTextPassLineWarningsDuplicatesAndOverBudget(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "src")
	proj := filepath.Join(home, "proj")
	writeFile(t, filepath.Join(src, "dot_agents/AGENTS.md"), "# Global\n")
	writeFile(t, filepath.Join(src, "skills/alpha/SKILL.md"), "---\nname: alpha\ndescription: Alpha skill.\n---\n")
	writeFile(t, filepath.Join(src, "dot_agents/supagents/fmind-review-code.md"), "---\nname: fmind-review-code\ndescription: Review code.\n---\n")
	writeFile(t, filepath.Join(proj, "AGENTS.md"), "# Local\n")

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	// Clean pass with --check (non-quiet) and -q (non-check) both render the PASS summary line.
	for _, opts := range []contextbudget.Options{
		{Project: proj, Source: src, Check: true},
		{Project: proj, Source: src, Quiet: true},
	} {
		out.Reset()
		if err := contextbudget.Run(t.Context(), s, opts); err != nil {
			t.Fatalf("clean run (%+v) failed: %v", opts, err)
		}
		if !strings.Contains(out.String(), "PASS context <") || !strings.Contains(out.String(), "subagents <") {
			t.Fatalf("expected PASS summary line for %+v, got %q", opts, out.String())
		}
	}

	// Non-blocking AGENTS.md warnings appear on --check PASS line and in non-check text report.
	writeFile(t, filepath.Join(src, "dot_agents/AGENTS.md"), strings.Repeat("g", 9000))
	writeFile(t, filepath.Join(proj, "AGENTS.md"), strings.Repeat("l", 5000))
	out.Reset()
	if err := contextbudget.Run(t.Context(), s, contextbudget.Options{Project: proj, Source: src, Check: true}); err != nil {
		t.Fatalf("warn pass --check failed: %v", err)
	}
	for _, want := range []string{"PASS context <", "WARN", "global AGENTS.md", "local AGENTS.md"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("warn pass --check missing %q in %q", want, out.String())
		}
	}

	// Duplicate skill + duplicate subagent + warnings without --check/--quiet render full sections and top offenders.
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
	rep, err := contextbudget.BuildReport(t.Context(), proj, "", src, home)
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
	rep, err = contextbudget.BuildReport(t.Context(), proj, "", src, home)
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
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	if err := contextbudget.Run(t.Context(), s, contextbudget.Options{Project: proj, Source: src, Check: true}); err != nil {
		t.Fatalf("51-line --check should pass with warning, got: %v", err)
	}
	for _, want := range []string{"PASS context <", "WARN", "local AGENTS.md 51 > 50 lines"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("--check PASS line missing %q in %q", want, out.String())
		}
	}
}
