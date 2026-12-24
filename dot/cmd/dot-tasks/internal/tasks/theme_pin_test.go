package tasks

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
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

	tmplCalls := 0
	tmplRunner := &testkit.FakeRunner{
		RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
			if len(args) >= 4 && args[0] == "chezmoi" && args[3] == "execute-template" {
				tmplCalls++
				rendered := strings.ReplaceAll(opts.Input, "{{ .rgColor }}", "blue")
				return runner.CommandResult{Stdout: rendered}, nil
			}
			return runner.CommandResult{}, nil
		},
	}
	stale, err := checkCopiedThemeBlocks(t.Context(), root, tmplRunner, readUpstream)
	if err != nil || len(stale) != 0 {
		t.Fatalf("matching blocks = (%v, %v), want empty", stale, err)
	}
	if tmplCalls != 1 {
		t.Fatalf("expected chezmoi execute-template to run once for .tmpl, got %d", tmplCalls)
	}

	writeThemeFile(t, rgPath, "--colors=path:fg:red\n")
	writeThemeFile(t, starshipPath, "palette = \"other\"\n[palettes.fmind]\nblue = \"#0055ff\"\n")
	stale, err = checkCopiedThemeBlocks(t.Context(), root, tmplRunner, readUpstream)
	if err != nil || len(stale) != 2 {
		t.Fatalf("drifted blocks = (%v, %v), want 2 stale findings", stale, err)
	}
	if tmplCalls != 2 {
		t.Fatalf("expected chezmoi execute-template to run for drifted .tmpl, got %d", tmplCalls)
	}
	joined := strings.Join(stale, "\n")
	if !strings.Contains(joined, "dot_config/ripgrep/config.tmpl") || !strings.Contains(joined, "dot_config/starship.toml") {
		t.Fatalf("missing drifted file names in %q", joined)
	}
}

func TestFetchThemeArchiveSHA256AndRunThemePin(t *testing.T) {
	t.Parallel()

	payload := []byte("fake-theme-tarball-content")
	sum := sha256.Sum256(payload)
	wantDigest := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			_, _ = w.Write(payload)
		case "/notfound":
			http.Error(w, "missing", http.StatusNotFound)
		default:
			_, _ = w.Write(bytes.Repeat([]byte("z"), 1024))
		}
	}))
	t.Cleanup(srv.Close)

	got, err := fetchThemeArchiveSHA256(t.Context(), srv.Client(), srv.URL+"/ok", 4096)
	if err != nil || got != wantDigest {
		t.Fatalf("fetchThemeArchiveSHA256 ok = (%q, %v), want %q", got, err, wantDigest)
	}
	if _, err := fetchThemeArchiveSHA256(t.Context(), srv.Client(), srv.URL+"/notfound", 4096); err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Fatalf("expected HTTP 404 error, got %v", err)
	}
	if _, err := fetchThemeArchiveSHA256(t.Context(), srv.Client(), srv.URL+"/big", 128); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("expected oversize error, got %v", err)
	}
	if _, err := FetchThemeArchiveSHA256(t.Context(), "not-a-sha"); err == nil {
		t.Fatal("expected invalid revision error")
	}

	// End-to-end runThemePinWithFetcher updates .chezmoiexternal.toml.tmpl cleanly.
	root := t.TempDir()
	revOld := strings.Repeat("a", 40)
	revNew := strings.Repeat("b", 40)
	tmpl := strings.Join([]string{
		`{{ $rev := "` + revOld + `" }}`,
		`[".agents"]`,
		`    url = "https://github.com/fmind/theme/archive/{{ $rev }}.tar.gz"`,
		`    checksum.sha256 = "` + strings.Repeat("1", 64) + `"`,
		`    include = [`,
		`        "*/DESIGN.md",`,
		`    ]`,
	}, "\n") + "\n"
	writeThemeFile(t, filepath.Join(root, ".chezmoiexternal.toml.tmpl"), tmpl)
	writeThemeFile(t, filepath.Join(root, "dot_config/ripgrep/config.tmpl"), "--colors=path:fg:blue\n")
	writeThemeFile(t, filepath.Join(root, "dot_config/starship.toml"), "palette = \"fmind\"\n[palettes.fmind]\nblue = \"#0055ff\"\n")

	rStub := &testkit.FakeRunner{
		RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "chezmoi" {
				return runner.CommandResult{Stdout: opts.Input}, nil
			}
			if slices.Contains(args, "rev-parse") {
				return runner.CommandResult{Stdout: revNew + "\n"}, nil
			}
			if slices.Contains(args, "fetch") {
				files := map[string]string{
					"DESIGN.md":                      "# Design\n",
					"themes/ripgrep/fmind.ripgreprc": "--colors=path:fg:blue\n",
					"themes/starship/fmind.toml":     "palette = \"fmind\"\n[palettes.fmind]\nblue = \"#0055ff\"\n",
				}
				for rel, content := range files {
					full := filepath.Join(opts.Dir, rel)
					if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
						return runner.CommandResult{}, err
					}
					if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
						return runner.CommandResult{}, err
					}
				}
			}
			return runner.CommandResult{}, nil
		},
	}
	var out, errBuf bytes.Buffer
	err = runThemePinWithFetcher(t.Context(), root, rStub, revNew, func(string) (string, error) {
		return wantDigest, nil
	}, &out, &errBuf)
	if err != nil {
		t.Fatalf("runThemePinWithFetcher failed: %v (stderr=%s)", err, errBuf.String())
	}
	updated, err := os.ReadFile(filepath.Join(root, ".chezmoiexternal.toml.tmpl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updated), revNew) || !strings.Contains(string(updated), wantDigest) {
		t.Fatalf("updated template missing new rev/digest:\n%s", updated)
	}
	if !strings.Contains(out.String(), revNew) {
		t.Fatalf("stdout missing pinned rev: %q", out.String())
	}
}

func TestSelectThemeTag(t *testing.T) {
	t.Parallel()

	v9 := strings.Repeat("1", 40)
	v12Tag := strings.Repeat("2", 40)
	v12Commit := strings.Repeat("3", 40)
	v13RC := strings.Repeat("4", 40)
	lsOut := strings.Join([]string{
		v9 + "\trefs/tags/v9.0.0",
		v12Tag + "\trefs/tags/v12.0.0",
		v12Commit + "\trefs/tags/v12.0.0^{}",
		v13RC + "\trefs/tags/v13.0.0-rc.1",
		strings.Repeat("5", 40) + "\trefs/tags/not-a-tag",
	}, "\n")

	got, err := selectThemeTag(lsOut, "")
	if err != nil {
		t.Fatalf("selectThemeTag latest: %v", err)
	}
	if got.tag != "v12.0.0" || got.sha != v12Commit {
		t.Fatalf("selectThemeTag latest = (%q, %q), want (v12.0.0, %q)", got.tag, got.sha, v12Commit)
	}

	gotV9, err := selectThemeTag(lsOut, "v9.0.0")
	if err != nil || gotV9.sha != v9 {
		t.Fatalf("selectThemeTag explicit v9.0.0 = (%+v, %v), want %q", gotV9, err, v9)
	}

	if _, err := selectThemeTag(lsOut, "v99.0.0"); err == nil {
		t.Fatal("expected error for missing explicit release tag")
	}
	if _, err := selectThemeTag(v13RC+"\trefs/tags/v13.0.0-rc.1\n", ""); err == nil {
		t.Fatal("expected error when only prerelease tags exist")
	}
}
