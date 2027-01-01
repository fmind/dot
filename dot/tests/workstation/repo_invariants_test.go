package workstation_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/testkit"
)

var (
	installMinMiseRe     = regexp.MustCompile(`(?m)^MINIMUM_MISE_VERSION="([0-9.]+)"$`)
	workflowMinMiseRe    = regexp.MustCompile(`(?m)^\s+min_version:\s*["']?([0-9.]+)["']?\s*$`)
	workflowPinnedMiseRe = regexp.MustCompile(`(?m)^\s+version:\s*["']?([0-9.]+)["']?\s*$`)
)

func TestRuffCacheLivesOutsideChezmoiSourceTree(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	ruffCfg := testkit.ReadTOMLMap(t, filepath.Join(root, "ruff.toml"))
	cacheDir, ok := ruffCfg["cache-dir"].(string)
	if !ok || !strings.HasPrefix(cacheDir, "~/") {
		t.Fatalf("expected cache-dir starting with ~/, got %#v", ruffCfg["cache-dir"])
	}

	tmp := t.TempDir()
	repo := filepath.Join(tmp, "chezmoi")
	sub := filepath.Join(repo, "sub")
	testkit.CopyFile(t, filepath.Join(root, "dot_config/ruff/ruff.toml"), filepath.Join(repo, "dot_config/ruff/ruff.toml"))
	testkit.CopyFile(t, filepath.Join(root, "ruff.toml"), filepath.Join(repo, "ruff.toml"))
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "sample.py"), []byte("\"\"\"Sample module.\"\"\"\n\nVALUE = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "nested.py"), []byte("\"\"\"Nested module.\"\"\"\n\nVALUE = 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	home := filepath.Join(tmp, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	ruffBin := testkit.RequireNativeBinary(t, "ruff")
	env := testkit.EnvWithout(testkit.BaseEnv(t, home), "RUFF_CACHE_DIR")
	for _, cwd := range []string{repo, sub} {
		for _, args := range [][]string{{"check", "."}, {"format", "--check", "."}} {
			res := testkit.Run(t, testkit.RunOpts{Dir: cwd, Env: env}, ruffBin, args...)
			if res.ExitCode != 0 {
				t.Fatalf("ruff %v in %s failed (%d):\n%s\n%s", args, cwd, res.ExitCode, res.Stdout, res.Stderr)
			}
		}
	}
	for _, unexpected := range []string{filepath.Join(repo, ".ruff_cache"), filepath.Join(sub, ".ruff_cache")} {
		if _, err := os.Stat(unexpected); err == nil {
			t.Fatalf("unexpected ruff cache in source tree: %s", unexpected)
		}
	}
	wantCache := filepath.Join(home, strings.TrimPrefix(cacheDir, "~/"))
	if info, err := os.Stat(wantCache); err != nil || !info.IsDir() {
		t.Fatalf("expected ruff cache dir %s: %v", wantCache, err)
	}
}

func TestRepositorySkillsSyncViaHook(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	matches, err := filepath.Glob(filepath.Join(root, "skills", "*", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	packages := make([]string, 0, len(matches))
	for _, m := range matches {
		packages = append(packages, filepath.Base(filepath.Dir(m)))
	}
	slices.Sort(packages)
	if len(packages) == 0 {
		t.Fatal("expected at least one skill package")
	}

	tmp := testkit.RealTempDir(t)
	home := filepath.Join(tmp, "home")
	src := filepath.Join(tmp, "source")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range packages {
		p := filepath.Join(src, "skills", name, "SKILL.md")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("---\nname: "+name+"\n---\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	testkit.CopyFile(t, filepath.Join(root, "run_after_setup.sh"), filepath.Join(src, "run_after_setup.sh"))
	testkit.CopyFile(t, filepath.Join(root, "private_dot_gemini/private_config/symlink_skills"), filepath.Join(src, "private_dot_gemini/private_config/symlink_skills"))
	if err := os.WriteFile(filepath.Join(src, ".chezmoiignore"), []byte("skills\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	catalog := filepath.Join(home, ".agents/skills")
	if err := os.MkdirAll(filepath.Join(catalog, "local-custom"), 0o755); err != nil {
		t.Fatal(err)
	}
	retiredLink := filepath.Join(catalog, "retired-skill")
	if err := os.Symlink(filepath.Join(src, "skills", "retired-skill"), retiredLink); err != nil {
		t.Fatal(err)
	}
	foreignTarget := filepath.Join(tmp, "foreign-skill")
	if err := os.MkdirAll(foreignTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	foreignLink := filepath.Join(catalog, "foreign-skill")
	if err := os.Symlink(foreignTarget, foreignLink); err != nil {
		t.Fatal(err)
	}

	cfg := filepath.Join(tmp, "chezmoi.toml")
	if err := os.WriteFile(cfg, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(tmp, "state.boltdb")
	env := []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
	testkit.RunChezmoi(t, src, cfg, "", env, "apply", "--force", "--destination", home, "--persistent-state", state)

	for _, name := range packages {
		got, err := os.Readlink(filepath.Join(catalog, name))
		if err != nil {
			t.Fatalf("missing skill link %s: %v", name, err)
		}
		if want := filepath.Join(src, "skills", name); got != want {
			t.Fatalf("skill link %s -> %q, want %q", name, got, want)
		}
	}
	if _, err := os.Lstat(retiredLink); err == nil {
		t.Fatal("retired checkout skill link should have been pruned")
	}
	if got, err := os.Readlink(foreignLink); err != nil || got != foreignTarget {
		t.Fatalf("foreign skill link disturbed: target=%q err=%v", got, err)
	}
	if _, err := os.Stat(filepath.Join(catalog, "local-custom")); err != nil {
		t.Fatalf("local-custom skill directory disturbed: %v", err)
	}
	if got, err := os.Readlink(filepath.Join(home, ".gemini/config/skills")); err != nil || got != "../../.agents/skills" {
		t.Fatalf("host ~/.gemini/config/skills -> %q (err=%v), want ../../.agents/skills", got, err)
	}

	for attempt := range 2 {
		if err := os.Remove(filepath.Join(catalog, packages[0])); err != nil {
			t.Fatal(err)
		}
		testkit.RunChezmoi(t, src, cfg, "", env, "apply", "--force", "--destination", home, "--persistent-state", state)
		if got, err := os.Readlink(filepath.Join(catalog, packages[0])); err != nil || got != filepath.Join(src, "skills", packages[0]) {
			t.Fatalf("attempt %d: skill link %s did not recover on rerun: target=%q err=%v", attempt+1, packages[0], got, err)
		}
	}
	if err := os.RemoveAll(catalog); err != nil {
		t.Fatal(err)
	}
	testkit.RunChezmoi(t, src, cfg, "", env, "apply", "--force", "--destination", home, "--persistent-state", state)
	for _, name := range packages {
		if got, err := os.Readlink(filepath.Join(catalog, name)); err != nil || got != filepath.Join(src, "skills", name) {
			t.Fatalf("skill link %s did not recover after catalog wipe: target=%q err=%v", name, got, err)
		}
	}
}

func TestDotGolangciMatchesTemplate(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmplCfg := testkit.ReadYAMLMap(t, filepath.Join(root, "skills/go/templates/golangci.yml"))
	dotCfg := testkit.ReadYAMLMap(t, filepath.Join(root, "dot/.golangci.yml"))

	// Normalize intentional dot-only testkit exclusion.
	linters, _ := dotCfg["linters"].(map[string]any)
	exclusions, _ := linters["exclusions"].(map[string]any)
	if rules, ok := exclusions["rules"].([]any); ok {
		for _, raw := range rules {
			r, _ := raw.(map[string]any)
			if r["path"] == "(_test\\.go|internal/testkit/)" {
				r["path"] = "_test\\.go"
			}
		}
	}

	if diff := cmp.Diff(tmplCfg, dotCfg); diff != "" {
		t.Fatalf("dot/.golangci.yml drifted from skills/go/templates/golangci.yml (-want +got):\n%s", diff)
	}
}

func compareDotVersions(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	n := max(len(pa), len(pb))
	for i := range n {
		var va, vb int
		if i < len(pa) {
			va, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			vb, _ = strconv.Atoi(pb[i])
		}
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	return 0
}

func TestMiseMinVersionSync(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	want, ok := testkit.ReadTOMLMap(t, filepath.Join(root, "mise.toml"))["min_version"].(string)
	if !ok || strings.TrimSpace(want) == "" {
		t.Fatal("mise.toml: missing min_version")
	}
	for _, tc := range []struct {
		rel string
		re  *regexp.Regexp
	}{
		{"install.sh", installMinMiseRe},
		{".github/workflows/ci.yml", workflowMinMiseRe},
	} {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(tc.rel)))
		if err != nil {
			t.Fatalf("read %s: %v", tc.rel, err)
		}
		matches := tc.re.FindAllStringSubmatch(string(raw), -1)
		if len(matches) != 1 {
			t.Errorf("%s: expected 1 mise min_version pin, found %d", tc.rel, len(matches))
			continue
		}
		if matches[0][1] != want {
			t.Errorf("%s: mise min_version = %q, want %q", tc.rel, matches[0][1], want)
		}
	}

	secRaw, err := os.ReadFile(filepath.Join(root, ".github/workflows/security.yml"))
	if err != nil {
		t.Fatalf("read .github/workflows/security.yml: %v", err)
	}
	secMatches := workflowPinnedMiseRe.FindAllStringSubmatch(string(secRaw), -1)
	if len(secMatches) != 1 {
		t.Fatalf(".github/workflows/security.yml: expected 1 pinned mise version, found %d", len(secMatches))
	}
	if compareDotVersions(secMatches[0][1], want) < 0 {
		t.Errorf(".github/workflows/security.yml: pinned mise version %q is older than mise.toml min_version %q", secMatches[0][1], want)
	}
}
