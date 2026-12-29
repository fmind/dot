package contextbudget_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	home := t.TempDir()
	t.Setenv("HOME", home)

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

	rep, err := contextbudget.BuildReport(proj, "", src, home)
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
	err = contextbudget.Run(s, contextbudget.Options{Project: proj, Source: src, Check: true, AsJSON: true, Quiet: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	if errBuf.Len() != 0 {
		t.Fatalf("expected empty stderr on failing --check --json, got %q", errBuf.String())
	}
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if passed, _ := doc["passed"].(bool); passed {
		t.Fatal("expected passed=false in JSON report")
	}
	if _, hasEntries := doc["entries"]; hasEntries {
		t.Fatalf("expected quiet JSON report to omit entries, got %#v", doc["entries"])
	}

	out.Reset()
	errBuf.Reset()
	err = contextbudget.Run(s, contextbudget.Options{Project: proj, Source: src, Check: true, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 || errBuf.Len() != 0 {
		t.Fatalf("non-quiet check --json = (err=%v, stderr=%q)", err, errBuf.String())
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if _, hasEntries := doc["entries"]; hasEntries {
		t.Fatalf("expected default --json report without --details to omit entries, got %#v", doc["entries"])
	}

	out.Reset()
	errBuf.Reset()
	err = contextbudget.Run(s, contextbudget.Options{Project: proj, Source: src, Check: true, AsJSON: true, Details: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 || errBuf.Len() != 0 {
		t.Fatalf("check --json --details = (err=%v, stderr=%q)", err, errBuf.String())
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if entries, ok := doc["entries"].([]any); !ok || len(entries) == 0 {
		t.Fatalf("expected --json --details report to include entries, got %#v", doc["entries"])
	}

	if _, ok := errors.AsType[*errs.UsageError](contextbudget.Run(s, contextbudget.Options{Project: proj, Quiet: true, Details: true})); !ok {
		t.Fatalf("expected usage error for --quiet --details")
	}
}

func TestBuildGlobalReportIgnoresProjectAndHandlesAbsentRoots(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	// Missing global roots produce zeroed passing report.
	emptyRep, err := contextbudget.BuildGlobalReport(home)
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
	rep, err := contextbudget.BuildGlobalReport(home)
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
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeFile(t, filepath.Join(home, ".agents/skills/demo/SKILL.md"), "---\nname: demo\ndescription: Demo.\n---\n# Demo\n")
	if err := os.MkdirAll(filepath.Join(home, ".agents/skills/nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, ".agents/skills/demo"), filepath.Join(home, ".agents/skills/nested/demo")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(home, ".agents/supagents/_base.md"), "---\nname: _base\n---\nHEADER "+strings.Repeat("b", 400)+"\n{{BODY}}\nFOOTER\n")
	writeFile(t, filepath.Join(home, ".agents/supagents/rev.md"), "---\nextends: _base\nname: rev\ndescription: Reviewer.\n---\nCHILD\n")
	rep, err := contextbudget.BuildGlobalReport(home)
	if err != nil {
		t.Fatalf("BuildGlobalReport: %v", err)
	}
	if !rep.Passed || len(rep.Duplicates) != 0 {
		t.Fatalf("expected symlinked skill deduped in BuildGlobalReport, got passed=%v dups=%+v", rep.Passed, rep.Duplicates)
	}
	if rep.Totals["global"].OnDemandSubagentFileEstimatedTokens < 100 {
		t.Fatalf("expected expanded subagent body tokens >= 100, got %+v", rep.Totals["global"])
	}
}

func TestRunTextOutputDetailsAndPassLine(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	src := filepath.Join(home, "src")
	proj := filepath.Join(home, "proj")
	writeFile(t, filepath.Join(src, "dot_agents/AGENTS.md"), "# Global\n")
	writeFile(t, filepath.Join(src, "skills/alpha/SKILL.md"), "---\nname: alpha\ndescription: Alpha skill.\n---\n# Alpha body\n")
	writeFile(t, filepath.Join(src, "dot_agents/supagents/fmind-review-code.md"), "---\nname: fmind-review-code\ndescription: Review code.\n---\n# Reviewer\n")
	writeFile(t, filepath.Join(proj, "AGENTS.md"), "# Local\n")

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	if err := contextbudget.Run(s, contextbudget.Options{Project: proj, Source: src}); err != nil {
		t.Fatalf("text summary run failed: %v", err)
	}
	if !strings.Contains(out.String(), "SCOPE") || !strings.Contains(out.String(), "PASS") {
		t.Fatalf("unexpected text summary:\n%s", out.String())
	}

	out.Reset()
	if err := contextbudget.Run(s, contextbudget.Options{Project: proj, Source: src, Details: true}); err != nil {
		t.Fatalf("details run failed: %v", err)
	}
	if !strings.Contains(out.String(), "DISC_TOK") || !strings.Contains(out.String(), "alpha") || !strings.Contains(out.String(), "AGENTS.md") {
		t.Fatalf("unexpected details output (must include AGENTS.md):\n%s", out.String())
	}

	out.Reset()
	if err := contextbudget.Run(s, contextbudget.Options{Project: proj, Source: src, Check: true, Quiet: true}); err != nil {
		t.Fatalf("quiet check pass failed: %v", err)
	}
	if !strings.Contains(out.String(), "PASS") {
		t.Fatalf("expected PASS line, got %q", out.String())
	}

	// Duplicate skill triggers failing text errors under --check --quiet.
	writeFile(t, filepath.Join(proj, ".agents/skills/alpha/SKILL.md"), "---\nname: alpha\ndescription: Dup.\n---\n")
	var failOut bytes.Buffer
	sErr := app.New("", true, strings.NewReader(""), &failOut, &bytes.Buffer{})
	sErr.Home = home
	err := contextbudget.Run(sErr, contextbudget.Options{Project: proj, Source: src, Check: true, Quiet: true})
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
	if _, err := contextbudget.WalkCatalog(filepath.Join(root, "la"), "skill", nil, false, false); err == nil || !strings.Contains(err.Error(), "traversal limit") {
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
	_, err := contextbudget.BuildReport(root, "", sub, root)
	coded, ok := errors.AsType[*errs.CodedError](err)
	if !ok || coded.Code != "not_found" || coded.Hint != "Pass --source .. when running with go -C dot." {
		t.Fatalf("got err=%v, want CodedError(not_found) with go -C dot hint", err)
	}
}

func TestCompiledProjectSupagentsNotFlaggedAsDuplicate(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	src := filepath.Join(home, "src")
	proj := filepath.Join(home, "proj")
	writeFile(t, filepath.Join(src, "dot_agents/AGENTS.md"), "# Global\n")
	writeFile(t, filepath.Join(src, "skills/alpha/SKILL.md"), "---\nname: alpha\ndescription: Alpha skill.\n---\n")
	writeFile(t, filepath.Join(src, "dot_agents/supagents/fmind-review-code.md"), "---\nname: fmind-review-code\ndescription: Global reviewer.\n---\n")
	writeFile(t, filepath.Join(proj, "AGENTS.md"), "# Local\n")
	writeFile(t, filepath.Join(proj, ".agents/supagents/pub-review-content.md"), "---\nname: pub-review-content\ndescription: Local reviewer.\n---\n")
	writeFile(t, filepath.Join(proj, ".agents/agents/pub-review-content.md"), "---\nname: pub-review-content\ndescription: Compiled AGY output.\n---\n")
	writeFile(t, filepath.Join(proj, ".github/agents/pub-review-content.agent.md"), "---\nname: pub-review-content\ndescription: Compiled Copilot output.\n---\n")

	rep, err := contextbudget.BuildReport(proj, "", src, home)
	if err != nil {
		t.Fatalf("BuildReport: %v", err)
	}
	if !rep.Passed || len(rep.DuplicateSubagents) != 0 {
		t.Fatalf("compiled project supagents must not trigger duplicate subagents: passed=%v dups=%+v", rep.Passed, rep.DuplicateSubagents)
	}
}
