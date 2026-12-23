package configsync_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/configsync"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/state"
)

func TestJSONCPreserves64BitIntegersAndStripsComments(t *testing.T) {
	t.Parallel()

	raw := "// header comment\n{\n  /* block */\n  \"big\": 9007199254740993,\n  \"flag\": true,\n  \"url\": \"https://example.com//keep/*keep*/\",\n}\n"
	obj, err := configsync.ParseJSONObject(raw, "spec.jsonc", "jsonc")
	if err != nil {
		t.Fatal(err)
	}
	if obj["big"] != configsync.JSONNumber("9007199254740993") {
		t.Fatalf("big = %#v, want exact JSONNumber", obj["big"])
	}
	if obj["url"] != "https://example.com//keep/*keep*/" {
		t.Fatalf("url corrupted: %q", obj["url"])
	}
	rendered := configsync.FormatJSONObject(obj)
	if !strings.Contains(rendered, "9007199254740993") {
		t.Fatalf("rendered lost precision:\n%s", rendered)
	}
	if _, err := configsync.ParseJSONObject(`{"bad": /* unclosed`, "bad.jsonc", "jsonc"); err == nil {
		t.Fatal("expected unterminated block comment error")
	}
}

func FuzzJSONC(f *testing.F) {
	f.Add(`{"a": 1, "b": "/*"}`)
	f.Add("// c\n{\"x\": [1, 2,],}")
	f.Fuzz(func(_ *testing.T, input string) {
		_, _ = configsync.ParseJSONObject(input, "fuzz.jsonc", "jsonc")
	})
}

func TestSyncConfigsCheckDiffJSONAndSkillPruning(t *testing.T) {
	home := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = resolved
	}
	src := filepath.Join(home, "src")
	t.Setenv("HOME", home)

	if err := os.MkdirAll(filepath.Join(src, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}
	spec := `{"target":"~/.app/settings.json","mode":"0600","defaults":{"keep":true},"managed":{"enforced":"on"},"remove":["old"]}`
	if err := os.WriteFile(filepath.Join(src, "configs/app.json"), []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	skillDir := filepath.Join(src, "skills/demo")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("# Demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	skillsCatalog := filepath.Join(home, ".agents/skills")
	if err := os.MkdirAll(skillsCatalog, 0o755); err != nil {
		t.Fatal(err)
	}
	retiredLink := filepath.Join(skillsCatalog, "retired")
	retiredTarget := filepath.Join(src, "skills/retired")
	if err := os.Symlink(retiredTarget, retiredLink); err != nil {
		t.Fatal(err)
	}
	foreignLink := filepath.Join(skillsCatalog, "other")
	foreignTarget := filepath.Join(home, "external-skill")
	if err := os.Symlink(foreignTarget, foreignLink); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(home, ".app/settings.json")
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(`{"old":1,"custom":9007199254740993}`), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := state.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	if err := configsync.Run(t.Context(), s, configsync.Options{Source: src, Diff: true, Quiet: true}); errs.CodeOf(err) != errs.CodeUsage {
		t.Fatalf("expected usage error for --diff --quiet, got %v", err)
	}

	out.Reset()
	if err := configsync.Run(t.Context(), s, configsync.Options{Source: src, Diff: true}); err != nil {
		t.Fatalf("standalone --diff failed: %v", err)
	}
	diffOut := out.String()
	for _, want := range []string{
		"--- a/~/.app/settings.json",
		`+  "enforced": "on"`,
		"+ symlink ~/.agents/skills/demo -> " + skillDir,
		"+ symlink ~/.gemini/config/skills -> ../../.agents/skills",
		"- symlink ~/.agents/skills/retired -> " + retiredTarget,
	} {
		if !strings.Contains(diffOut, want) {
			t.Fatalf("--diff output missing %q:\n%s", want, diffOut)
		}
	}
	out.Reset()

	err := configsync.Run(t.Context(), s, configsync.Options{Source: src, Check: true, Quiet: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	if !strings.Contains(out.String(), "would update") {
		t.Fatalf("unexpected sync check output:\n%s", out.String())
	}

	out.Reset()
	if err := configsync.Run(t.Context(), s, configsync.Options{Source: src}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Contains(text, `"old"`) || !strings.Contains(text, `"keep": true`) || !strings.Contains(text, `"enforced": "on"`) || !strings.Contains(text, "9007199254740993") {
		t.Fatalf("unexpected merged target:\n%s", text)
	}
	if got, err := os.Readlink(filepath.Join(skillsCatalog, "demo")); err != nil || got != skillDir {
		t.Fatalf("demo skill link = (%q, %v), want %q", got, err, skillDir)
	}
	if got, err := os.Readlink(filepath.Join(home, ".gemini/config/skills")); err != nil || got != "../../.agents/skills" {
		t.Fatalf("gemini skills link = (%q, %v), want ../../.agents/skills", got, err)
	}
	if _, err := os.Lstat(retiredLink); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("retired symlink was not pruned: err=%v", err)
	}
	if got, err := os.Readlink(foreignLink); err != nil || got != foreignTarget {
		t.Fatalf("foreign symlink modified: (%q, %v), want %q", got, err, foreignTarget)
	}
}

func TestUnifiedDiffContextPrefixIsSpace(t *testing.T) {
	t.Parallel()

	diff := configsync.UnifiedDiff(t.Context(), "line1\nold\nline3\n", "line1\nnew\nline3\n", "a/file", "b/file")
	lines := strings.Split(strings.TrimSuffix(diff, "\n"), "\n")
	if len(lines) < 5 {
		t.Fatalf("unexpected diff:\n%s", diff)
	}
	want := []string{"--- a/file", "+++ b/file", "@@ -1,3 +1,3 @@", " line1", "-old", "+new", " line3"}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("diff =\n%q\nwant\n%q", lines, want)
	}
}

func TestSyncConfigsRunsHooksForExplicitNonDefaultSource(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	src := filepath.Join(home, "worktree")
	if err := os.MkdirAll(filepath.Join(src, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}
	supDir := filepath.Join(src, "dot_agents", "supagents")
	if err := os.MkdirAll(supDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(supDir, "fmind-review-code.md"), []byte("# code\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fakeBin := filepath.Join(home, "bin")
	if err := os.MkdirAll(fakeBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fakeBin, "supagents"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fakeBin)

	results, err := configsync.SyncConfigs(t.Context(), configsync.ConfigsOptions{
		Source: src,
		Home:   home,
		OSName: "linux",
		Write:  false,
		Runner: hookStubRunner{runFn: func(_ context.Context, args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if filepath.Base(args[0]) == "supagents" && len(args) >= 2 && args[1] == "--version" {
				return runner.CommandResult{Stdout: "supagents 1.0.0\n"}, nil
			}
			return runner.CommandResult{}, nil
		}},
	})
	if err != nil {
		t.Fatalf("SyncConfigs failed: %v", err)
	}
	found := false
	for _, r := range results {
		if r.Spec == "hook:supagents" && r.Status == "changed" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected hook:supagents changed result for explicit non-default source, got %+v", results)
	}
}
