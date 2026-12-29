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

	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/testkit"
)

var (
	reviewerRefRe  = regexp.MustCompile(`\bfmind-review-[a-z0-9]+(?:-[a-z0-9]+)*\b`)
	inlineURLRe    = regexp.MustCompile(`(?i)https?://[^\s` + "`" + `"')>]+`)
	rawHTMLLinkRe  = regexp.MustCompile(`(?i)<(?:img|a)\b`)
	inlineCodeRe   = regexp.MustCompile("`[^`]*`")
	hostToolLeakRe = regexp.MustCompile("(?i)\\b(?:send_input|view_file|search_web|read_file|run_command|manage_task|write_file|edit_file|invoke_subagent|send_message|ask_question)\\b|`kill`")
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
	copilot, _ := meta["COPILOT"].(map[string]any)
	strictTools, hasStrictTools := copilot["strict-tools-list"].(bool)
	includeInst, hasIncludeInst := copilot["include-custom-instructions"].(bool)
	if !hasStrictTools || !strictTools || !hasIncludeInst || includeInst {
		t.Fatalf("unexpected COPILOT policy: %v", copilot)
	}
	piCfg, _ := meta["PI"].(map[string]any)
	if piCfg["thinking"] != "medium" {
		t.Fatalf("unexpected PI thinking default: %v", piCfg)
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
	}, supagentsBin, "build", "--strict", "--dry-run", "--scope", "global", "--source-dir", srcDir)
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
	}, supagentsBin, "build", "--strict", "--scope", "global", "--source-dir", "dot_agents/supagents")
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
			if host == "COPILOT" {
				st, hasST := fm["strict-tools-list"].(bool)
				ici, hasICI := fm["include-custom-instructions"].(bool)
				if !hasST || !st || !hasICI || ici {
					t.Fatalf("%s/%s unsafe COPILOT frontmatter: %v", host, entry.Name(), fm)
				}
			}
			if host == "PI" {
				wantThinking := "medium"
				if stem == "fmind-review-code" || stem == "fmind-review-design" || stem == "fmind-review-security" {
					wantThinking = "high"
				}
				if fm["thinking"] != wantThinking {
					t.Fatalf("%s/%s thinking = %v, want %q", host, entry.Name(), fm["thinking"], wantThinking)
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

func TestSupagentSourceContracts(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	dir := filepath.Join(root, "dot_agents", "supagents")
	info, err := os.Lstat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		t.Fatalf("dot_agents/supagents must be a regular directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	reviewers := expectedReviewers(t)
	bodies := make(map[string]string, len(entries))
	extends := make(map[string]string, len(entries))
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		rel := "dot_agents/supagents/" + e.Name()
		fi, lerr := os.Lstat(p)
		if lerr != nil {
			t.Fatalf("%s: %v", rel, lerr)
		}
		if fi.Mode()&os.ModeSymlink != 0 || fi.IsDir() || !fi.Mode().IsRegular() {
			t.Fatalf("%s: must be a regular file, not symlink or dir", rel)
		}
		data, rerr := os.ReadFile(p)
		if rerr != nil {
			t.Fatalf("%s: %v", rel, rerr)
		}
		if !utf8.Valid(data) {
			t.Fatalf("%s: not valid UTF-8", rel)
		}
		text := string(data)
		if r, kind, unsafe := report.FindUnsafeChar(text); unsafe {
			t.Fatalf("%s: unsafe character (%s) U+%04X", rel, kind, r)
		}
		meta, body, perr := contextbudget.ParseFrontmatterMeta(text, rel)
		if perr != nil {
			t.Fatalf("%s: %v", rel, perr)
		}
		stem := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		if !strings.HasPrefix(e.Name(), "_") {
			if meta.Name != stem {
				t.Fatalf("%s: frontmatter name %q != stem %q", rel, meta.Name, stem)
			}
			descLen := utf8.RuneCountInString(strings.TrimSpace(meta.Description))
			if descLen < 1 || descLen > 200 {
				t.Fatalf("%s: description length %d outside 1..200", rel, descLen)
			}
		}
		if leak := hostToolLeakRe.FindString(body); leak != "" {
			t.Fatalf("%s: host-specific tool name %q forbidden in shared source", rel, leak)
		}
		assertSafeBody(t, rel, body, reviewers)
		bodies[stem] = body
		extends[stem] = strings.TrimSpace(meta.Extends)
	}

	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, "_") || filepath.Ext(name) != ".md" {
			continue
		}
		stem := strings.TrimSuffix(name, ".md")
		cur := stem
		compiled := bodies[cur]
		resolved := false
		for range 5 {
			parent := extends[cur]
			if parent == "" {
				resolved = true
				break
			}
			parentBody, ok := bodies[parent]
			if !ok {
				t.Fatalf("dot_agents/supagents/%s: unknown extends target %q", name, parent)
			}
			if !strings.Contains(parentBody, "{{BODY}}") {
				t.Fatalf("dot_agents/supagents/%s: extends target %q missing {{BODY}}", name, parent)
			}
			compiled = strings.ReplaceAll(parentBody, "{{BODY}}", strings.TrimSpace(compiled))
			cur = parent
		}
		if !resolved {
			t.Fatalf("dot_agents/supagents/%s: extends chain exceeds depth 5", name)
		}
		if n := utf8.RuneCountInString(strings.TrimSpace(compiled)); n >= 7000 {
			t.Fatalf("dot_agents/supagents/%s: compiled body is %d chars (max <7000)", name, n)
		}
	}
}
