package tasks

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/runner"
)

func writeThemeFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCopiedThemeRegistryMatchesRepo(t *testing.T) {
	t.Parallel()

	root, err := FindRoot()
	if err != nil {
		t.Fatalf("FindRoot: %v", err)
	}
	cmd := exec.CommandContext(t.Context(), "git", "grep", "--untracked", "-l", "fmind/theme/blob/main/themes/", "--", ":!dot/")
	cmd.Dir = root
	unset := runner.LocalGitEnvVars()
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if !slices.Contains(unset, k) {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git grep failed: %v", err)
	}
	got := strings.Fields(string(out))
	want := make([]string, len(copiedThemes))
	for i, spec := range copiedThemes {
		want[i] = spec.source
	}
	slices.Sort(got)
	slices.Sort(want)
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("copiedThemes mismatch (-want +got):\n%s", diff)
	}
}

func TestVerifyExternalThemeIncludes(t *testing.T) {
	t.Parallel()

	tmpl := strings.Join([]string{
		`[".agents"]`,
		`    include = [`,
		`        "*/DESIGN.md",`,
		`        "*/themes/{yazi,bat}",`,
		`        "*/themes/yazi/fmind.toml",`,
		`    ]`,
	}, "\n")
	dir := t.TempDir()
	writeThemeFile(t, filepath.Join(dir, "DESIGN.md"), "# Design\n")
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()

	if err := VerifyExternalThemeIncludes(tmpl, root); err == nil || !strings.Contains(err.Error(), "themes/yazi/fmind.toml") {
		t.Fatalf("expected missing theme include error, got %v", err)
	}
	writeThemeFile(t, filepath.Join(dir, "themes/yazi/fmind.toml"), "[flavor]\n")
	if err := VerifyExternalThemeIncludes(tmpl, root); err != nil {
		t.Fatalf("unexpected error when all includes exist: %v", err)
	}
}

func TestParseThemeConfig(t *testing.T) {
	t.Parallel()

	tomlCfg, err := ParseThemeConfig("palette = \"fmind\"\n[palettes.fmind]\nblue = \"#0055ff\"\n", "themes/starship/fmind.toml")
	if err != nil {
		t.Fatalf("ParseThemeConfig(.toml): %v", err)
	}
	if tomlCfg["palette"] != "fmind" {
		t.Fatalf("palette = %v, want fmind", tomlCfg["palette"])
	}

	rgCfg, err := ParseThemeConfig("# comment\n--smart-case\n--colors=path:fg:blue\n--colors=match:style:bold\n", "themes/ripgrep/fmind.ripgreprc")
	if err != nil {
		t.Fatalf("ParseThemeConfig(.ripgreprc): %v", err)
	}
	colors, ok := rgCfg["colors"].([]any)
	if !ok || len(colors) != 2 || colors[0] != "--colors=path:fg:blue" || colors[1] != "--colors=match:style:bold" {
		t.Fatalf("colors = %#v, want 2 --colors lines", rgCfg["colors"])
	}

	if _, err := ParseThemeConfig("key: value\n", "themes/other/fmind.yaml"); err == nil {
		t.Fatal("expected error for unsupported theme format")
	}
}

func TestValidateArchiveRedirect(t *testing.T) {
	t.Parallel()

	makeReq := func(raw string) *http.Request {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		return &http.Request{URL: u}
	}

	for _, allowed := range []string{
		"https://github.com/fmind/theme/archive/abc.tar.gz",
		"https://codeload.github.com/fmind/theme/tar.gz/abc",
	} {
		if err := validateArchiveRedirect(makeReq(allowed), []*http.Request{{}}); err != nil {
			t.Fatalf("expected %s to be allowed, got %v", allowed, err)
		}
	}
	if err := validateArchiveRedirect(makeReq("http://github.com/fmind/theme/archive/abc.tar.gz"), nil); err == nil {
		t.Fatal("expected http scheme redirect to fail")
	}
	if err := validateArchiveRedirect(makeReq("https://evil.example/archive.tar.gz"), nil); err == nil {
		t.Fatal("expected untrusted host redirect to fail")
	}
	if err := validateArchiveRedirect(makeReq("https://github.com/fmind/theme/archive/abc.tar.gz"), make([]*http.Request, 10)); err == nil {
		t.Fatal("expected 10-redirect limit to fail")
	}
}

type echoTemplateRunner struct {
	calls int
}

func (*echoTemplateRunner) Which(cmd string) (string, bool) { return "/usr/bin/" + cmd, true }
func (e *echoTemplateRunner) Run(_ context.Context, args []string, opts runner.RunOptions) (runner.CommandResult, error) {
	if len(args) >= 4 && args[0] == "chezmoi" && args[3] == "execute-template" {
		e.calls++
		rendered := strings.ReplaceAll(opts.Input, "{{ .rgColor }}", "blue")
		return runner.CommandResult{Stdout: rendered}, nil
	}
	return runner.CommandResult{}, nil
}

func (*echoTemplateRunner) Interactive(context.Context, []string, runner.InteractiveOptions) (int, error) {
	return 0, nil
}
func (*echoTemplateRunner) RequiresTTY() bool { return false }

func TestCheckCopiedThemeBlocks(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	upRG := "--colors=path:fg:blue\n"
	upStarship := "palette = \"fmind\"\n[palettes.fmind]\nblue = \"#0055ff\"\n"
	upstream := map[string][]byte{
		"themes/ripgrep/fmind.ripgreprc": []byte(upRG),
		"themes/starship/fmind.toml":     []byte(upStarship),
	}
	readUpstream := func(rel string) ([]byte, error) {
		return upstream[rel], nil
	}

	rgPath := filepath.Join(root, "dot_config/ripgrep/config.tmpl")
	starshipPath := filepath.Join(root, "dot_config/starship.toml")
	writeThemeFile(t, rgPath, "--smart-case\n--colors=path:fg:{{ .rgColor }}\n")
	writeThemeFile(t, starshipPath, upStarship)

	tmplRunner := &echoTemplateRunner{}
	stale, err := checkCopiedThemeBlocks(t.Context(), root, tmplRunner, readUpstream)
	if err != nil || len(stale) != 0 {
		t.Fatalf("matching blocks = (%v, %v), want empty", stale, err)
	}
	if tmplRunner.calls != 1 {
		t.Fatalf("expected chezmoi execute-template to run once for .tmpl, got %d", tmplRunner.calls)
	}

	writeThemeFile(t, rgPath, "--colors=path:fg:red\n")
	writeThemeFile(t, starshipPath, "palette = \"other\"\n[palettes.fmind]\nblue = \"#0055ff\"\n")
	stale, err = checkCopiedThemeBlocks(t.Context(), root, tmplRunner, readUpstream)
	if err != nil || len(stale) != 2 {
		t.Fatalf("drifted blocks = (%v, %v), want 2 stale findings", stale, err)
	}
	if tmplRunner.calls != 2 {
		t.Fatalf("expected chezmoi execute-template to run for drifted .tmpl, got %d", tmplRunner.calls)
	}
	joined := strings.Join(stale, "\n")
	if !strings.Contains(joined, "dot_config/ripgrep/config.tmpl") || !strings.Contains(joined, "dot_config/starship.toml") {
		t.Fatalf("missing drifted file names in %q", joined)
	}
}
