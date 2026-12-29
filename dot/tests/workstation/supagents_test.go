package workstation_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/go-cmp/cmp"
	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/testkit"
)

var (
	reviewerRefRe = regexp.MustCompile(`\bfmind-review-[a-z0-9]+(?:-[a-z0-9]+)*\b`)
	inlineURLRe   = regexp.MustCompile(`(?i)https?://[^\s` + "`" + `"')>]+`)
	rawHTMLLinkRe = regexp.MustCompile(`(?i)<(?:img|a)\b`)
	inlineCodeRe  = regexp.MustCompile("`[^`]*`")
)

func expectedReviewers(tb testing.TB) map[string]bool {
	tb.Helper()
	matches, err := filepath.Glob(filepath.Join(testkit.RepoRoot(tb), "dot_agents/supagents/fmind-review-*.md"))
	if err != nil {
		tb.Fatal(err)
	}
	out := make(map[string]bool, len(matches))
	for _, m := range matches {
		out[strings.TrimSuffix(filepath.Base(m), ".md")] = true
	}
	return out
}

func splitFrontmatter(tb testing.TB, path string) (map[string]any, string) {
	tb.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		tb.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		tb.Fatalf("%s: symlinks are forbidden", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		tb.Fatal(err)
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if len(lines) == 0 || lines[0] != "---" {
		tb.Fatalf("%s: missing opening YAML delimiter", path)
	}
	closing := -1
	for i := 1; i < len(lines); i++ {
		if lines[i] == "---" {
			closing = i
			break
		}
	}
	if closing < 0 {
		tb.Fatalf("%s: missing closing YAML delimiter", path)
	}
	var meta map[string]any
	if err := yaml.Unmarshal([]byte(strings.Join(lines[1:closing], "\n")), &meta); err != nil {
		tb.Fatalf("%s: parse frontmatter: %v", path, err)
	}
	if meta == nil {
		tb.Fatalf("%s: expected YAML mapping", path)
	}
	return meta, strings.TrimSpace(strings.Join(lines[closing+1:], "\n"))
}

func assertSafeBody(tb testing.TB, name, body string, reviewers map[string]bool) {
	tb.Helper()
	var kept []string
	inFence := false
	for line := range strings.SplitSeq(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if !inFence {
			kept = append(kept, inlineCodeRe.ReplaceAllString(line, ""))
		}
	}
	cleaned := strings.Join(kept, "\n")
	if inlineURLRe.MatchString(cleaned) {
		tb.Fatalf("%s: inline URL forbidden", name)
	}
	if rawHTMLLinkRe.MatchString(cleaned) {
		tb.Fatalf("%s: raw HTML link/image forbidden", name)
	}
	if strings.Contains(name, "fmind-review-") || strings.HasPrefix(name, "_reviewer") {
		for _, ref := range reviewerRefRe.FindAllString(cleaned, -1) {
			if !reviewers[ref] {
				tb.Fatalf("%s: unexpected reviewer ref %q", name, ref)
			}
		}
	}
}

func TestReviewerTemplateIsReadOnly(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmplPath := filepath.Join(root, "skills/subagent/templates/reviewer.md")
	meta, body := splitFrontmatter(t, tmplPath)
	agy, _ := meta["AGY"].(map[string]any)
	inheritMCP, hasInheritMCP := agy["inheritMcp"].(bool)
	if agy["commandExecutionPolicy"] != "off" || !hasInheritMCP || inheritMCP {
		t.Fatalf("unexpected AGY policy: %v", agy)
	}
	wantByHost := map[string]map[string]bool{
		"AGY":     {"view_file": true, "finish": true},
		"COPILOT": {"read": true, "search": true},
		"PI":      {"read": true, "grep": true, "find": true, "ls": true},
	}
	for host, allowed := range wantByHost {
		cfg, _ := meta[host].(map[string]any)
		tools, ok := cfg["tools"].([]any)
		if !ok || len(tools) == 0 {
			t.Fatalf("reviewer template %s missing tools list: %v", host, cfg)
		}
		for _, raw := range tools {
			tool, _ := raw.(string)
			if !allowed[tool] {
				t.Fatalf("reviewer template %s has disallowed tool %q", host, tool)
			}
		}
	}
	assertSafeBody(t, "reviewer.md", body, expectedReviewers(t))

	srcDir := t.TempDir()
	raw, err := os.ReadFile(tmplPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "org-review-role.md"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	supagentsBin := testkit.RequireNativeBinary(t, "supagents")
	res := testkit.Run(t, testkit.RunOpts{
		Dir: root,
		Env: testkit.BaseEnv(t, t.TempDir()),
	}, supagentsBin, "build", "--strict", "--dry-run", "--global", "--source-dir", srcDir)
	if res.ExitCode != 0 {
		t.Fatalf("reviewer template supagents dry-run failed (%d): %s%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}

func TestSupagentsCompilesReadOnlyToGlobalTargets(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	supagentsBin := testkit.RequireNativeBinary(t, "supagents")
	res := testkit.Run(t, testkit.RunOpts{
		Dir: root,
		Env: testkit.BaseEnv(t, tmp),
	}, supagentsBin, "build", "--strict", "--global", "--source-dir", "dot_agents/supagents")
	if res.ExitCode != 0 {
		t.Fatalf("supagents build failed (%d): %s%s", res.ExitCode, res.Stdout, res.Stderr)
	}

	reviewers := expectedReviewers(t)
	allowedTools := map[string]map[string]bool{
		"AGY":     {"view_file": true, "finish": true},
		"COPILOT": {"read": true, "search": true},
		"PI":      {"read": true, "grep": true, "find": true, "ls": true},
	}
	agyWebTools := map[string]bool{"view_file": true, "search_web": true, "finish": true}
	targets := map[string]struct{ dir, suffix string }{
		"AGY":     {filepath.Join(tmp, ".gemini/config/agents"), ".md"},
		"COPILOT": {filepath.Join(tmp, ".copilot/agents"), ".agent.md"},
		"PI":      {filepath.Join(tmp, ".pi/agent/agents"), ".md"},
	}

	for host, tgt := range targets {
		entries, err := os.ReadDir(tgt.dir)
		if err != nil {
			t.Fatalf("read %s dir %s: %v", host, tgt.dir, err)
		}
		found := make(map[string]bool, len(entries))
		for _, entry := range entries {
			stem := strings.TrimSuffix(entry.Name(), tgt.suffix)
			found[stem] = true
			fm, body := splitFrontmatter(t, filepath.Join(tgt.dir, entry.Name()))
			if fm["name"] != stem {
				t.Fatalf("%s/%s name = %v, want %q", host, entry.Name(), fm["name"], stem)
			}
			tools, ok := fm["tools"].([]any)
			if !ok || len(tools) == 0 {
				t.Fatalf("%s/%s tools must be non-empty list, got %#v", host, entry.Name(), fm["tools"])
			}
			allowed := allowedTools[host]
			if host == "AGY" && stem == "fmind-review-factcheck" {
				allowed = agyWebTools
			}
			for _, raw := range tools {
				name, _ := raw.(string)
				if !allowed[name] {
					t.Fatalf("%s/%s unexpected tool %q", host, entry.Name(), name)
				}
			}
			if host == "AGY" {
				im, hasIM := fm["inheritMcp"].(bool)
				ed, _ := fm["excludeDefaultComponents"].(bool)
				ic, hasIC := fm["inheritCustomizations"].(bool)
				if fm["commandExecutionPolicy"] != "off" || !hasIM || im || !ed || !hasIC || ic {
					t.Fatalf("%s/%s unsafe AGY frontmatter: %v", host, entry.Name(), fm)
				}
			}
			assertSafeBody(t, host+"/"+entry.Name(), body, reviewers)
			if n := utf8.RuneCountInString(body); n >= 7000 {
				t.Fatalf("%s/%s compiled body is %d chars; must be below 7000", host, entry.Name(), n)
			}
			if strings.Contains(body, "send_input") {
				t.Fatalf("%s/%s leaked host tool name send_input", host, entry.Name())
			}
		}
		if diff := cmp.Diff(reviewers, found); diff != "" {
			t.Fatalf("%s compiled reviewers mismatch (-want +got):\n%s", host, diff)
		}
	}
}

func TestSupagentsLockfilePinsMatchBetweenRepoAndGlobalMise(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	readToolVersions := func(lockPath string) []string {
		t.Helper()
		lock := readTOMLMap(t, lockPath)
		tools, _ := lock["tools"].(map[string]any)
		entries, _ := tools["github:fmind/supagents"].([]any)
		var versions []string
		for _, raw := range entries {
			e, _ := raw.(map[string]any)
			if v, ok := e["version"].(string); ok {
				versions = append(versions, v)
			}
		}
		return versions
	}
	repoVersions := readToolVersions(filepath.Join(root, "mise.lock"))
	globalVersions := readToolVersions(filepath.Join(root, "dot_config/mise/mise.lock"))
	if len(repoVersions) != 1 || len(globalVersions) != 1 || repoVersions[0] != globalVersions[0] {
		t.Fatalf("supagents pin mismatch: repo=%v global=%v", repoVersions, globalVersions)
	}
}
