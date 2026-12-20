package contextbudget_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/state"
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
	if rep.Schema != "dot.context/v6" {
		t.Fatalf("schema = %q, want dot.context/v6", rep.Schema)
	}
	if rep.Totals["global"].AgentsCharacters != 5 {
		t.Fatalf("agents_characters = %d, want 5 (runes, not 6 bytes)", rep.Totals["global"].AgentsCharacters)
	}
	if rep.Passed || len(rep.Duplicates) != 1 || len(rep.DuplicateSubagents) != 1 {
		t.Fatalf("expected skill and subagent duplicates: %+v", rep)
	}

	var out bytes.Buffer
	s := state.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	err = contextbudget.Run(s, contextbudget.Options{Project: proj, Source: src, Check: true, AsJSON: true, Quiet: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	var quietDoc map[string]any
	if err := json.Unmarshal(out.Bytes(), &quietDoc); err != nil {
		t.Fatal(err)
	}
	if _, hasEntries := quietDoc["entries"]; hasEntries {
		t.Fatal("quiet JSON must omit entries")
	}

	if err := contextbudget.Run(s, contextbudget.Options{Project: proj, Quiet: true, Details: true}); errs.CodeOf(err) != errs.CodeUsage {
		t.Fatalf("expected usage error for --quiet --details, got %v", err)
	}
}

func TestParseFrontmatterRejectsDuplicatesAndNesting(t *testing.T) {
	t.Parallel()

	if _, _, err := contextbudget.ParseFrontmatter("---\nname: a\nname: b\n---\n", "x.md"); err == nil {
		t.Fatal("expected duplicate key error")
	}
	deep := "---\na: " + strings.Repeat("[", 100) + strings.Repeat("]", 100) + "\n---\n"
	if _, _, err := contextbudget.ParseFrontmatter(deep, "y.md"); err == nil {
		t.Fatal("expected nesting error")
	}
}
