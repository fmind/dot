package skills_test

import (
	"encoding/json/v2"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/testkit"
)

func skillLoadsCatalog() []string {
	out := make([]string, 0, 10)
	out = append(out, "alpha", "beta")
	for i := range 8 {
		out = append(out, fmt.Sprintf("bulk-%d", i))
	}
	return out
}

func writeJSONL(tb testing.TB, path string, rows []map[string]any) {
	tb.Helper()
	var b strings.Builder
	for _, row := range rows {
		data, err := json.Marshal(row)
		if err != nil {
			tb.Fatal(err)
		}
		b.Write(data)
		b.WriteByte('\n')
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		tb.Fatal(err)
	}
}

func skillMDPath(home, name string) string {
	return filepath.Join(home, ".agents/skills", name, "SKILL.md")
}

func setupSkillLoadsHome(tb testing.TB) string {
	tb.Helper()
	home := tb.TempDir()
	catalog := skillLoadsCatalog()
	for _, name := range catalog {
		writeFile(tb, home, filepath.Join(".agents/skills", name, "SKILL.md"), "---\nname: "+name+"\n---\n")
	}
	agy := filepath.Join(home, ".gemini/antigravity-cli/brain")
	writeJSONL(tb, filepath.Join(agy, "task/.system_generated/logs/transcript_full.jsonl"), []map[string]any{
		{"type": "USER_INPUT", "content": "private prompt quoting " + skillMDPath(home, "beta")},
		{"tool_calls": []any{map[string]any{"name": "read_file", "args": map[string]any{"AbsolutePath": skillMDPath(home, "alpha")}}}},
		{"tool_calls": []any{map[string]any{"name": "view_file", "args": map[string]any{"AbsolutePath": skillMDPath(home, "alpha")}}}},
		{"tool_calls": []any{map[string]any{"name": "run_command", "args": map[string]any{"CommandLine": "cat " + skillMDPath(home, "beta")}}}},
	})
	auditRows := make([]map[string]any, 0, len(catalog))
	for _, name := range catalog {
		auditRows = append(auditRows, map[string]any{
			"tool_calls": []any{map[string]any{"name": "read_file", "args": map[string]any{"AbsolutePath": skillMDPath(home, name)}}},
		})
	}
	writeJSONL(tb, filepath.Join(agy, "audit/.system_generated/logs/transcript.jsonl"), auditRows)
	return home
}

func runSkillLoads(tb testing.TB, home string, args ...string) testkit.Result {
	tb.Helper()
	dotBin := testkit.DotBinary(tb)
	cmdArgs := append([]string{"context", "loads"}, args...)
	return testkit.Run(tb, testkit.RunOpts{
		Env: testkit.BaseEnv(tb, home),
	}, dotBin, cmdArgs...)
}

type skillLoadsReport struct {
	Schema                string `json:"schema"`
	Sessions              int    `json:"sessions"`
	AuditSessionsExcluded int    `json:"audit_sessions_excluded"`
	Skills                []struct {
		Skill   string  `json:"skill"`
		Loads   int     `json:"loads"`
		Created *string `json:"created"`
		IsNew   bool    `json:"is_new"`
	} `json:"skills"`
}

func decodeSkillLoads(tb testing.TB, res testkit.Result) skillLoadsReport {
	tb.Helper()
	if res.ExitCode != 0 || res.Stderr != "" {
		tb.Fatalf("dot context loads failed: %+v", res)
	}
	var report skillLoadsReport
	if err := json.Unmarshal([]byte(res.Stdout), &report); err != nil {
		tb.Fatalf("decode report: %v\nstdout=%s", err, res.Stdout)
	}
	return report
}

func TestCountsAgyLoadsExcludesAuditsAndKeepsTranscriptPrivate(t *testing.T) {
	t.Parallel()
	home := setupSkillLoadsHome(t)
	report := decodeSkillLoads(t, runSkillLoads(t, home, "--json"))
	if report.Schema != "skillify.skill-loads/v2" || report.Sessions != 2 || report.AuditSessionsExcluded != 1 {
		t.Fatalf("unexpected report header: %+v", report)
	}
	if report.Skills[0].Skill != "alpha" || report.Skills[0].Loads != 1 || report.Skills[0].Created != nil || report.Skills[0].IsNew {
		t.Fatalf("unexpected top skill: %+v", report.Skills[0])
	}
	for _, row := range report.Skills[1:] {
		if row.Loads != 0 || row.IsNew {
			t.Fatalf("expected 0 load for %+v", row)
		}
	}
	txt := runSkillLoads(t, home)
	if txt.ExitCode != 0 || txt.Stderr != "" || strings.Contains(txt.Stdout, "private prompt") {
		t.Fatalf("unexpected text output: %+v", txt)
	}
	lines := splitLines(txt.Stdout)
	if lines[0] != "Skill loads over 30 days · sessions: 2 · audits excluded: 1" || lines[1] != "alpha  1" {
		t.Fatalf("unexpected text header: %v", lines)
	}
}

func TestSkillLoadsWindowAndBadArguments(t *testing.T) {
	t.Parallel()
	home := setupSkillLoadsHome(t)
	epoch := time.Unix(0, 0)
	_ = filepath.WalkDir(home, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".jsonl") {
			_ = os.Chtimes(p, epoch, epoch)
		}
		return nil
	})
	aged := decodeSkillLoads(t, runSkillLoads(t, home, "--json", "--days", "7"))
	if aged.Sessions != 0 {
		t.Fatalf("expected 0 sessions in window, got %d", aged.Sessions)
	}
	if res := runSkillLoads(t, home, "--days", "0"); res.ExitCode != 2 {
		t.Fatalf("expected exit 2 for --days 0, got %+v", res)
	}
	if res := runSkillLoads(t, home, "--skills", filepath.Join(home, "missing")); res.ExitCode != 2 || !strings.Contains(res.Stderr, "no skills found") {
		t.Fatalf("expected exit 2 no skills found, got %+v", res)
	}
}

func TestSubagentRollupsCompactPreferenceAndResourceReads(t *testing.T) {
	t.Parallel()
	home := setupSkillLoadsHome(t)
	appDir := filepath.Join(home, ".gemini/antigravity-cli")
	today := time.Now().UTC().Format(time.DateOnly)
	writeFile(t, home, ".agents/skills/bulk-6/SKILL.md", fmt.Sprintf("---\nname: bulk-6\nmetadata:\n  created: %q\n---\n", today))
	writeFile(t, home, ".agents/skills/bulk-3/SKILL.md", "---\nname: bulk-3\nmetadata:\n  created: \"2025-01-15\"\n---\n")
	writeJSONL(t, filepath.Join(appDir, "brain/child/.system_generated/logs/transcript.jsonl"), []map[string]any{
		{"tool_calls": []any{map[string]any{"name": "read_file", "args": map[string]any{"Path": skillMDPath(home, "beta")}}}},
	})
	py := testkit.RequireNativeBinary(t, "python3")
	dbScript := `import sqlite3, sys
with sqlite3.connect(sys.argv[1]) as conn:
    conn.execute("CREATE TABLE conversation_summaries (conversation_id TEXT, parent_conversation_id TEXT)")
    conn.executemany("INSERT INTO conversation_summaries VALUES (?, ?)", [("task", ""), ("child", "task"), ("cycle-a", "cycle-b"), ("cycle-b", "cycle-a")])
`
	if res := testkit.Run(t, testkit.RunOpts{}, py, "-I", "-c", dbScript, filepath.Join(appDir, "conversation_summaries.db")); res.ExitCode != 0 {
		t.Fatalf("sqlite setup failed: %+v", res)
	}
	quotedBulk4, err := json.Marshal(skillMDPath(home, "bulk-4"))
	if err != nil {
		t.Fatal(err)
	}
	bothLogs := filepath.Join(appDir, "brain/both/.system_generated/logs")
	writeJSONL(t, filepath.Join(bothLogs, "transcript.jsonl"), []map[string]any{
		{"tool_calls": []any{map[string]any{"name": "read_file", "args": map[string]any{"Path": string(quotedBulk4)}}}},
		{"tool_calls": []any{map[string]any{"name": "read_file", "args": map[string]any{"Path": filepath.Join(home, ".agents/skills/bulk-1/scripts/x.py")}}}},
		{"tool_calls": []any{map[string]any{"name": "read_file", "args": map[string]any{"Path": filepath.Join(home, ".agents/skills/bulk-1/assets/a.svg")}}}},
		{"tool_calls": []any{map[string]any{"name": "read_file", "args": map[string]any{"Path": filepath.Join(home, ".agents/skills/bulk-2/references/g.md")}}}},
	})
	writeJSONL(t, filepath.Join(bothLogs, "transcript_full.jsonl"), []map[string]any{
		{"tool_calls": []any{map[string]any{"name": "read_file", "args": map[string]any{"Path": skillMDPath(home, "bulk-5")}}}},
	})

	report := decodeSkillLoads(t, runSkillLoads(t, home, "--json"))
	if report.Sessions != 3 {
		t.Fatalf("sessions = %d, want 3", report.Sessions)
	}
	bySkill := make(map[string]int, len(report.Skills))
	for _, row := range report.Skills {
		bySkill[row.Skill] = row.Loads
		switch row.Skill {
		case "bulk-6":
			if row.Created == nil || *row.Created != today || !row.IsNew {
				t.Fatalf("unexpected bulk-6 row: %+v", row)
			}
		case "bulk-3":
			if row.Created == nil || *row.Created != "2025-01-15" || row.IsNew {
				t.Fatalf("unexpected bulk-3 row: %+v", row)
			}
		}
	}
	for k, want := range map[string]int{"alpha": 1, "beta": 1, "bulk-1": 1, "bulk-2": 1, "bulk-4": 1, "bulk-5": 0} {
		if bySkill[k] != want {
			t.Fatalf("bySkill[%s] = %d, want %d", k, bySkill[k], want)
		}
	}
	if !strings.Contains(runSkillLoads(t, home).Stdout, fmt.Sprintf("bulk-6(new:%s)", today)) {
		t.Fatal("missing new skill marker in text output")
	}
}

func TestInvalidUTF8EmptyAndUnreadableSkillsHandledSafely(t *testing.T) {
	t.Parallel()
	home := setupSkillLoadsHome(t)
	agy := filepath.Join(home, ".gemini/antigravity-cli/brain")
	lineBytes, err := json.Marshal(map[string]any{
		"tool_calls": []any{map[string]any{"name": "view_file", "args": map[string]any{"Path": skillMDPath(home, "bulk-7")}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	rawBad := append(append([]byte{}, lineBytes[:len(lineBytes)-1]...), []byte(",\"raw\":\"\xff\"}\n{\"broken\":\n")...)
	writeFile(t, agy, "utf8/.system_generated/logs/transcript.jsonl", string(rawBad))
	writeFile(t, agy, "empty/.system_generated/logs/transcript.jsonl", "")
	if err := os.MkdirAll(filepath.Join(home, ".agents/skills/broken-dir/SKILL.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	unreadable := writeFile(t, home, ".agents/skills/unreadable-skill/SKILL.md", "---\nname: unreadable-skill\n---\n")
	nonRoot := os.Geteuid() != 0
	if nonRoot {
		if err := os.Chmod(unreadable, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(unreadable, 0o644) })
	}
	report := decodeSkillLoads(t, runSkillLoads(t, home, "--json"))
	bySkill := make(map[string]int, len(report.Skills))
	for _, r := range report.Skills {
		bySkill[r.Skill] = r.Loads
	}
	if bySkill["bulk-7"] != 1 {
		t.Fatalf("bulk-7 loads = %d, want 1", bySkill["bulk-7"])
	}
	if _, ok := bySkill["broken-dir"]; ok {
		t.Fatal("broken-dir must be ignored")
	}
	if _, ok := bySkill["unreadable-skill"]; !ok {
		t.Fatal("unreadable-skill should still be listed")
	}
}

func TestGitCreatedDatesResolveFromRepositoryHistory(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	writeFile(t, repo, "skills/fresh-skill/SKILL.md", "---\nname: fresh-skill\ndescription: demo\n---\n")
	gitEnv := append(testkit.CleanGitEnv(tmp, ""), "GIT_AUTHOR_DATE=2026-03-15T12:00:00Z", "GIT_COMMITTER_DATE=2026-03-15T12:00:00Z")
	git := testkit.RequireNativeBinary(t, "git")
	for _, args := range [][]string{
		{"-C", repo, "init", "-q"},
		{"-C", repo, "add", "skills/fresh-skill/SKILL.md"},
		{"-C", repo, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "add skill"},
	} {
		if res := testkit.Run(t, testkit.RunOpts{Env: gitEnv}, git, args...); res.ExitCode != 0 {
			t.Fatalf("git %v failed: %s", args, res.Stderr)
		}
	}
	home := filepath.Join(tmp, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	report := decodeSkillLoads(t, runSkillLoads(t, home, "--json", "--skills", filepath.Join(repo, "skills")))
	if len(report.Skills) != 1 || report.Skills[0].Skill != "fresh-skill" || report.Skills[0].Created == nil || *report.Skills[0].Created != "2026-03-15" || report.Skills[0].IsNew {
		t.Fatalf("unexpected git created report: %+v", report.Skills)
	}
}

func TestCopilotCLIAndPiTranscriptsCountedSafely(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	for _, name := range []string{"alpha", "beta", "gamma"} {
		writeFile(t, home, filepath.Join(".agents/skills", name, "SKILL.md"), "---\nname: "+name+"\n---\n")
	}
	copilotLog := filepath.Join(home, ".copilot/session-state/sess-1/events.jsonl")
	writeJSONL(t, copilotLog, []map[string]any{
		{"type": "assistant.message", "data": map[string]any{"toolRequests": []any{map[string]any{"name": "view", "arguments": map[string]any{"path": skillMDPath(home, "alpha")}}}}},
		{"type": "tool.execution_start", "data": map[string]any{"toolName": "read_file", "arguments": map[string]any{"path": skillMDPath(home, "beta")}}},
	})
	f, err := os.OpenFile(copilotLog, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("{not-json\n")
	_ = f.Close()

	piLog := filepath.Join(home, ".pi/agent/sessions/2026/session.jsonl")
	writeJSONL(t, piLog, []map[string]any{
		{"type": "message", "message": map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "toolCall", "name": "read", "arguments": map[string]any{"path": skillMDPath(home, "gamma")}}}}},
	})
	pf, err := os.OpenFile(piLog, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = pf.WriteString("{\"broken\":\n")
	_ = pf.Close()

	report := decodeSkillLoads(t, runSkillLoads(t, home, "--json"))
	if report.Sessions != 2 {
		t.Fatalf("sessions = %d, want 2", report.Sessions)
	}
	for _, row := range report.Skills {
		if row.Loads != 1 {
			t.Fatalf("expected 1 load for %s, got %d", row.Skill, row.Loads)
		}
	}
}

func TestUnclosedFrontmatterDoesNotParseBodyCreatedDate(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	writeFile(t, home, ".agents/skills/hr-skill/SKILL.md", "---\n\nBody text\ncreated: 2026-01-02\n")
	report := decodeSkillLoads(t, runSkillLoads(t, home, "--json"))
	if report.Skills[0].Created != nil {
		t.Fatalf("expected nil created date, got %q", *report.Skills[0].Created)
	}
}
