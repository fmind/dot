package sync_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/state"
	"github.com/fmind/dot/dot/internal/sync"
)

func TestJSONCPreserves64BitIntegersAndStripsComments(t *testing.T) {
	t.Parallel()

	raw := "// header comment\n{\n  /* block */\n  \"big\": 9007199254740993,\n  \"flag\": true,\n  \"url\": \"https://example.com//keep/*keep*/\",\n}\n"
	obj, err := sync.ParseJSONObject(raw, "spec.jsonc", "jsonc")
	if err != nil {
		t.Fatal(err)
	}
	if obj.Values["big"] != sync.JSONNumber("9007199254740993") {
		t.Fatalf("big = %#v, want exact JSONNumber", obj.Values["big"])
	}
	if obj.Values["url"] != "https://example.com//keep/*keep*/" {
		t.Fatalf("url corrupted: %q", obj.Values["url"])
	}
	rendered := sync.FormatJSONObject(obj)
	if !strings.Contains(rendered, "9007199254740993") {
		t.Fatalf("rendered lost precision:\n%s", rendered)
	}
	if _, err := sync.ParseJSONObject(`{"bad": /* unclosed`, "bad.jsonc", "jsonc"); err == nil {
		t.Fatal("expected unterminated block comment error")
	}
}

func FuzzJSONC(f *testing.F) {
	f.Add(`{"a": 1, "b": "/*"}`)
	f.Add("// c\n{\"x\": [1, 2,],}")
	f.Fuzz(func(_ *testing.T, input string) {
		_, _ = sync.ParseJSONObject(input, "fuzz.jsonc", "jsonc")
	})
}

func TestSyncConfigsCheckDiffJSONAndSkillPruning(t *testing.T) {
	home := t.TempDir()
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

	if err := sync.Run(t.Context(), s, sync.Options{Source: src, Diff: true, AsJSON: true}); errs.CodeOf(err) != errs.CodeUsage {
		t.Fatalf("expected usage error for --diff --json, got %v", err)
	}

	err := sync.Run(t.Context(), s, sync.Options{Source: src, Check: true, AsJSON: true, Quiet: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	var rep struct {
		Schema  string        `json:"schema"`
		Changed bool          `json:"changed"`
		Results []sync.Result `json:"results"`
	}
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Schema != "dot.sync/v1" || !rep.Changed || len(rep.Results) == 0 {
		t.Fatalf("unexpected sync report: %+v", rep)
	}

	out.Reset()
	if err := sync.Run(t.Context(), s, sync.Options{Source: src}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Contains(text, `"old"`) || !strings.Contains(text, `"enforced": "on"`) || !strings.Contains(text, "9007199254740993") {
		t.Fatalf("unexpected merged target:\n%s", text)
	}
}

func TestUnifiedDiffContextPrefixIsSpace(t *testing.T) {
	t.Parallel()

	diff := sync.UnifiedDiff("line1\nold\nline3\n", "line1\nnew\nline3\n", "a/file", "b/file")
	lines := strings.Split(strings.TrimSuffix(diff, "\n"), "\n")
	if len(lines) < 5 {
		t.Fatalf("unexpected diff:\n%s", diff)
	}
	want := []string{"--- a/file", "+++ b/file", "@@ -1,3 +1,3 @@", " line1", "-old", "+new", " line3"}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("diff =\n%q\nwant\n%q", lines, want)
	}
}
