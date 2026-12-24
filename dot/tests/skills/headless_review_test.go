package skills_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func writeFakeAgy(tb testing.TB, binDir, logPath, outputJSON string) {
	tb.Helper()
	py := testkit.RequireNativeBinary(tb, "python3")
	script := fmt.Sprintf(`#!%s
import json, sys
from pathlib import Path
with Path(%q).open("a") as f:
    f.write(json.dumps({"args": sys.argv[1:], "cwd": str(Path.cwd())}) + "\n")
print(%q)
`, py, logPath, outputJSON)
	testkit.WriteExecutable(tb, filepath.Join(binDir, "agy"), script, 0o755)
}

func TestHeadlessReviewRequiresExplicitModelAndPreflightsUntrustedPaths(t *testing.T) {
	t.Parallel()
	dot := testkit.DotBinary(t)
	if res := testkit.Run(t, testkit.RunOpts{}, dot, "review", "--mode", "code", "--base", "-bad"); res.ExitCode != 2 {
		t.Fatalf("expected exit 2 on invalid --base, got %+v", res)
	}
	if res := testkit.Run(t, testkit.RunOpts{}, dot, "review", "--mode", "code", "--model", "gemini-helium-medium", "--effort", "medium"); res.ExitCode != 2 {
		t.Fatalf("expected exit 2 on effort+suffix conflict, got %+v", res)
	}

	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	logPath := filepath.Join(tmp, "agy.jsonl")
	okOut := `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"PASS"}}`
	writeFakeAgy(t, binDir, logPath, okOut)
	schema := writeFile(t, tmp, "schema.json", "{}")

	repo := filepath.Join(tmp, "repo")
	sub := filepath.Join(repo, "pkg")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	git := testkit.RequireNativeBinary(t, "git")
	gitEnv := testkit.CleanGitEnv(tmp, "")
	if res := testkit.Run(t, testkit.RunOpts{Env: gitEnv}, git, "init", "-q", repo); res.ExitCode != 0 {
		t.Fatalf("git init failed: %s", res.Stderr)
	}
	env := testkit.BaseEnv(t, tmp, "PATH="+binDir+string(os.PathListSeparator)+filepath.Dir(git)+string(os.PathListSeparator)+"/usr/bin:/bin")

	for _, rel := range []string{".agents/hooks.json", ".agents/mcp_config.json", ".agents/plugins-local"} {
		target := writeFile(t, repo, rel, "{}")
		res := testkit.Run(t, testkit.RunOpts{Dir: sub, Env: env}, dot, "review", "--mode", "code", "--model", "gemini-helium-medium", "--schema", schema, "--skip-context-check")
		_ = os.Remove(target)
		if res.ExitCode == 0 || !strings.Contains(res.Stderr, "refusing untrusted repo agent path") {
			t.Fatalf("expected refusal for %s: %+v", rel, res)
		}
	}
	if _, err := os.Stat(logPath); err == nil {
		t.Fatal("agy must not run when preflight refuses repo")
	}
}

func TestHeadlessReviewFactcheckOutsideGitAndCodeFromSubdir(t *testing.T) {
	t.Parallel()
	dot := testkit.DotBinary(t)
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	logPath := filepath.Join(tmp, "agy.jsonl")
	okOut := `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"PASS"}}`
	writeFakeAgy(t, binDir, logPath, okOut)
	extract := writeFile(t, tmp, "extract.md", "# Claim\n")
	nonGit := filepath.Join(tmp, "no-git")
	if err := os.MkdirAll(nonGit, 0o755); err != nil {
		t.Fatal(err)
	}
	git := testkit.RequireNativeBinary(t, "git")
	env := testkit.BaseEnv(t, tmp, "PATH="+binDir+string(os.PathListSeparator)+filepath.Dir(git)+string(os.PathListSeparator)+"/usr/bin:/bin")

	// Uses embedded default review.schema.json when --schema is omitted and forwards --effort.
	fcRes := testkit.Run(t, testkit.RunOpts{Dir: nonGit, Env: env}, dot, "review", "--mode", "factcheck", "--model", "gemini-helium", "--effort", "medium", "--extract", extract, "--skip-context-check")
	if fcRes.ExitCode != 0 || !strings.Contains(fcRes.Stdout, `"PASS"`) {
		t.Fatalf("factcheck failed: %+v", fcRes)
	}
	fcLog, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(fcLog), `"--effort"`) || !strings.Contains(string(fcLog), `review.schema.json`) {
		t.Fatalf("expected --effort and embedded review.schema.json in agy call: %s", fcLog)
	}

	// Rejects symlinked extract file.
	symExtract := filepath.Join(tmp, "sym.md")
	if err := os.Symlink(extract, symExtract); err != nil {
		t.Fatal(err)
	}
	if r := testkit.Run(t, testkit.RunOpts{Dir: nonGit, Env: env}, dot, "review", "--mode", "factcheck", "--model", "gemini-helium", "--extract", symExtract); r.ExitCode == 0 || !strings.Contains(r.Stderr, "symlink") {
		t.Fatalf("expected symlink rejection, got %+v", r)
	}

	repo := filepath.Join(tmp, "repo")
	sub := filepath.Join(repo, "nested/pkg")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	gitEnv := testkit.CleanGitEnv(tmp, "")
	if r := testkit.Run(t, testkit.RunOpts{Env: gitEnv}, git, "init", "-q", repo); r.ExitCode != 0 {
		t.Fatalf("git init failed: %s", r.Stderr)
	}
	writeFile(t, repo, "a.txt", "hello\n")
	if r := testkit.Run(t, testkit.RunOpts{Env: gitEnv}, git, "-C", repo, "add", "a.txt"); r.ExitCode != 0 {
		t.Fatalf("git add failed: %s", r.Stderr)
	}
	_ = os.Remove(logPath)
	codeRes := testkit.Run(t, testkit.RunOpts{Dir: sub, Env: env}, dot, "review", "--mode", "code", "--model", "gemini-helium-medium", "--skip-context-check")
	if codeRes.ExitCode != 0 || !strings.Contains(codeRes.Stdout, `"PASS"`) {
		t.Fatalf("code review from subdir failed: %+v", codeRes)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	var call struct {
		Args []string `json:"args"`
		Cwd  string   `json:"cwd"`
	}
	if err := json.Unmarshal(data, &call); err != nil {
		t.Fatal(err)
	}
	resolvedRepo, err := filepath.EvalSymlinks(repo)
	if err != nil {
		resolvedRepo = repo
	}
	if call.Cwd != resolvedRepo || !strings.Contains(call.Args[len(call.Args)-1], resolvedRepo) {
		t.Fatalf("expected agy cwd=%s, got %+v", resolvedRepo, call)
	}

	// Bare code mode defaults to gemini-helium at medium effort, and repeatable --agent fans out in parallel.
	_ = os.Remove(logPath)
	defaultRes := testkit.Run(t, testkit.RunOpts{Dir: sub, Env: env}, dot, "review", "--mode", "code", "--skip-context-check")
	if defaultRes.ExitCode != 0 || !strings.Contains(defaultRes.Stdout, `"PASS"`) {
		t.Fatalf("default code review failed: %+v", defaultRes)
	}
	defaultLog, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(defaultLog), `"gemini-helium"`) || !strings.Contains(string(defaultLog), `"--effort"`) || !strings.Contains(string(defaultLog), `"medium"`) {
		t.Fatalf("expected default gemini-helium/medium in agy call: %s", defaultLog)
	}

	_ = os.Remove(logPath)
	multiRes := testkit.Run(t, testkit.RunOpts{Dir: sub, Env: env}, dot, "review", "--mode", "code", "--agent", "code", "--agent", "security", "--skip-context-check")
	if multiRes.ExitCode != 0 {
		t.Fatalf("parallel multi-agent review failed: %+v", multiRes)
	}
	var multiRep struct {
		Verdict string           `json:"verdict"`
		Agents  []map[string]any `json:"agents"`
	}
	if err := json.Unmarshal([]byte(multiRes.Stdout), &multiRep); err != nil || multiRep.Verdict != "PASS" || len(multiRep.Agents) != 2 {
		t.Fatalf("unexpected multi-agent output: %v %+v (%s)", err, multiRep, multiRes.Stdout)
	}
	multiLog, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(multiLog), `"fmind-review-code"`) || !strings.Contains(string(multiLog), `"fmind-review-security"`) {
		t.Fatalf("expected both reviewer agents in agy calls: %s", multiLog)
	}
}

func TestHeadlessReviewFailsClosedOnBadAgyPayloads(t *testing.T) {
	t.Parallel()
	dot := testkit.DotBinary(t)
	cases := []struct {
		name, payload, wantErr string
	}{
		{"invalid-json", "{bad", "invalid JSON"},
		{"non-object", "[]", "not a JSON object"},
		{"bad-status", `{"status":"ERROR","structured_output":{"verdict":"PASS"}}`, "status"},
		{"timeout-reason", `{"status":"SUCCESS","finished_reason":"print_timeout","structured_output":{"verdict":"PASS"}}`, "abnormally"},
		{"denied-actions", `{"status":"SUCCESS","finished_reason":null,"denied_actions":["read_url"],"structured_output":{"verdict":"PASS"}}`, "denied_actions"},
		{"bad-verdict", `{"status":"SUCCESS","structured_output":{"verdict":"MAYBE"}}`, "verdict"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			binDir := filepath.Join(tmp, "bin")
			writeFakeAgy(t, binDir, filepath.Join(tmp, "agy.jsonl"), tc.payload)
			extract := writeFile(t, tmp, "extract.md", "# Claim\n")
			env := testkit.BaseEnv(t, tmp, "PATH="+binDir+string(os.PathListSeparator)+"/usr/bin:/bin")
			res := testkit.Run(t, testkit.RunOpts{Dir: tmp, Env: env}, dot, "review", "--mode", "factcheck", "--model", "gemini-helium-medium", "--extract", extract, "--skip-context-check")
			if res.ExitCode == 0 || !strings.Contains(res.Stderr, tc.wantErr) {
				t.Fatalf("payload %s failed wrong: %+v", tc.name, res)
			}
		})
	}
}
