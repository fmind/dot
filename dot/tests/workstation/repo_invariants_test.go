package workstation_test

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/buildinfo"
	"github.com/fmind/dot/dot/internal/testkit"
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

func TestGlobalUVConfigDoesNotPoisonProjectLockfiles(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	uvCfg := testkit.ReadTOMLMap(t, filepath.Join(root, "dot_config/uv/uv.toml"))
	for _, forbidden := range []string{"exclude-newer", "exclude-newer-package"} {
		if _, exists := uvCfg[forbidden]; exists {
			t.Fatalf("dot_config/uv/uv.toml must not contain %q", forbidden)
		}
	}
}

func TestRepositorySkillsSyncViaOnchangeHook(t *testing.T) {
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
	// Mirror the real skills catalog layout in an isolated source dir and add a retired link + foreign/local entries.
	for _, name := range packages {
		p := filepath.Join(src, "skills", name, "SKILL.md")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("---\nname: "+name+"\n---\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	testkit.CopyFile(t, filepath.Join(root, "run_onchange_after_skill-links.sh.tmpl"), filepath.Join(src, "run_onchange_after_skill-links.sh.tmpl"))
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

	// Removing a link triggers onchange recovery on the next apply.
	if err := os.Remove(filepath.Join(catalog, packages[0])); err != nil {
		t.Fatal(err)
	}
	testkit.RunChezmoi(t, src, cfg, "", env, "apply", "--force", "--destination", home, "--persistent-state", state)
	if got, err := os.Readlink(filepath.Join(catalog, packages[0])); err != nil || got != filepath.Join(src, "skills", packages[0]) {
		t.Fatalf("skill link %s did not recover on rerun: target=%q err=%v", packages[0], got, err)
	}
}

func TestDotGolangciMatchesTemplate(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmplCfg := testkit.ReadYAMLMap(t, filepath.Join(root, "skills/go/templates/golangci.yml"))
	dotCfg := testkit.ReadYAMLMap(t, filepath.Join(root, "dot/.golangci.yml"))

	// Normalize intentional dot-only extensions (testkit/yamlx exclusions, dot-* depguard layer rules, yamlx forbidigo rule).
	linters, _ := dotCfg["linters"].(map[string]any)
	exclusions, _ := linters["exclusions"].(map[string]any)
	if rules, ok := exclusions["rules"].([]any); ok {
		var kept []any
		for _, raw := range rules {
			r, _ := raw.(map[string]any)
			if r["path"] == "(_test\\.go|internal/testkit/)" {
				r["path"] = "_test\\.go"
				kept = append(kept, r)
				continue
			}
			if r["text"] == "internal/yamlx" {
				continue
			}
			kept = append(kept, r)
		}
		exclusions["rules"] = kept
	}
	settings, _ := linters["settings"].(map[string]any)
	if dg, ok := settings["depguard"].(map[string]any); ok {
		if dgRules, ok := dg["rules"].(map[string]any); ok {
			for k := range dgRules {
				if strings.HasPrefix(k, "dot-") {
					delete(dgRules, k)
				}
			}
		}
	}
	if fb, ok := settings["forbidigo"].(map[string]any); ok {
		if forbids, ok := fb["forbid"].([]any); ok {
			var kept []any
			for _, raw := range forbids {
				item, _ := raw.(map[string]any)
				if item["pkg"] == "^go\\.yaml\\.in/yaml/v4$" {
					continue
				}
				kept = append(kept, item)
			}
			fb["forbid"] = kept
		}
	}

	if diff := cmp.Diff(tmplCfg, dotCfg); diff != "" {
		t.Fatalf("dot/.golangci.yml drifted from skills/go/templates/golangci.yml (-want +got):\n%s", diff)
	}
}

func TestCDWorkflowAndPrivacyRootInvariants(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	cd := testkit.ReadYAMLMap(t, filepath.Join(root, ".github/workflows/cd.yml"))
	jobs, _ := cd["jobs"].(map[string]any)
	release, _ := jobs["release"].(map[string]any)
	steps, _ := release["steps"].([]any)

	var setup map[string]any
	uploadIdx, attestIdx, publishIdx := -1, -1, -1
	for i, raw := range steps {
		s, _ := raw.(map[string]any)
		uses, _ := s["uses"].(string)
		run, _ := s["run"].(string)
		if strings.HasPrefix(uses, "jdx/mise-action@") {
			setup = s
		}
		if strings.Contains(run, "goreleaser release") {
			uploadIdx = i
			if !strings.Contains(run, "--draft") {
				t.Fatalf("goreleaser release step must pass --draft: %s", run)
			}
		}
		if strings.HasPrefix(uses, "actions/attest@") {
			attestIdx = i
		}
		if strings.Contains(run, "gh release edit") {
			publishIdx = i
			if !strings.Contains(run, "--draft=false") || !strings.Contains(run, "--verify-tag") {
				t.Fatalf("gh release edit step must pass --draft=false --verify-tag: %s", run)
			}
		}
	}
	if setup == nil {
		t.Fatal("cd.yml missing jdx/mise-action step")
	}
	withCfg, _ := setup["with"].(map[string]any)
	if cache, ok := withCfg["cache"].(bool); !ok || cache {
		t.Fatalf("jdx/mise-action cache = %v, want false", withCfg["cache"])
	}
	if _, hasVersion := withCfg["version"]; hasVersion {
		t.Fatal("jdx/mise-action must not pin version in cd.yml")
	}
	if uploadIdx < 0 || attestIdx < 0 || publishIdx < 0 || uploadIdx >= attestIdx || attestIdx >= publishIdx {
		t.Fatalf("expected upload (%d) < attest (%d) < publish (%d)", uploadIdx, attestIdx, publishIdx)
	}

	miseCfg := testkit.ReadTOMLMap(t, filepath.Join(root, "mise.toml"))
	tasksMap, _ := miseCfg["tasks"].(map[string]any)
	checkSec, _ := tasksMap["check:security"].(map[string]any)
	secRuns, _ := checkSec["run"].([]any)
	if !slices.ContainsFunc(secRuns, func(v any) bool {
		s, _ := v.(string)
		return strings.Contains(s, "privacy")
	}) {
		t.Fatalf("check:security missing privacy check: %v", secRuns)
	}

	lh := testkit.ReadYAMLMap(t, filepath.Join(root, "lefthook.yml"))
	preCommit, _ := lh["pre-commit"].(map[string]any)
	lhJobs, _ := preCommit["jobs"].([]any)
	var foundPrivacy bool
	for _, raw := range lhJobs {
		j, _ := raw.(map[string]any)
		if j["name"] != "check" {
			continue
		}
		grp, _ := j["group"].(map[string]any)
		subJobs, _ := grp["jobs"].([]any)
		for _, subRaw := range subJobs {
			sj, _ := subRaw.(map[string]any)
			if run, _ := sj["run"].(string); strings.Contains(run, "privacy --staged") {
				foundPrivacy = true
			}
		}
	}
	if !foundPrivacy {
		t.Fatal("lefthook.yml missing privacy --staged pre-commit job")
	}
	prePush, _ := lh["pre-push"].(map[string]any)
	if piped, _ := prePush["piped"].(bool); !piped {
		t.Fatalf("lefthook.yml pre-push must set piped: true: %v", prePush)
	}
}

func TestGoreleaserLDFlagsMatchBuildinfoVersion(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	goMod, err := os.ReadFile(filepath.Join(root, "dot/go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	modPath := ""
	for line := range strings.SplitSeq(string(goMod), "\n") {
		if after, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			modPath = strings.TrimSpace(after)
			break
		}
	}
	if modPath == "" {
		t.Fatal("dot/go.mod missing module path")
	}
	fnName := runtime.FuncForPC(reflect.ValueOf(buildinfo.EffectiveVersion).Pointer()).Name()
	if want, got := modPath+"/internal/buildinfo.Version", strings.TrimSuffix(fnName, ".EffectiveVersion")+".Version"; got != want {
		t.Fatalf("buildinfo version target = %q, want %q", got, want)
	}
	gr := testkit.ReadYAMLMap(t, filepath.Join(root, ".goreleaser.yaml"))
	gomod, _ := gr["gomod"].(map[string]any)
	if gomod["dir"] != "dot" {
		t.Fatalf(".goreleaser.yaml gomod.dir = %v, want %q", gomod["dir"], "dot")
	}
	builds, _ := gr["builds"].([]any)
	if len(builds) == 0 {
		t.Fatal(".goreleaser.yaml missing builds")
	}
	want := "{{ .ModulePath }}/internal/buildinfo.Version={{ .Version }}"
	for _, raw := range builds {
		b, _ := raw.(map[string]any)
		if b["dir"] != "dot" {
			t.Fatalf("build %v dir = %v, want %q", b["id"], b["dir"], "dot")
		}
		ldflags, _ := b["ldflags"].([]any)
		parts := make([]string, 0, len(ldflags))
		for _, f := range ldflags {
			if s, ok := f.(string); ok {
				parts = append(parts, s)
			}
		}
		joined := strings.Join(parts, " ")
		if !strings.Contains(joined, want) {
			t.Fatalf("build %v missing ldflags version %q (got %q)", b["id"], want, joined)
		}
		if strings.Contains(joined, modPath) {
			t.Fatalf("build %v must not hardcode module path %q (got %q)", b["id"], modPath, joined)
		}
		if strings.Contains(joined, "DOT_SOURCE_DIGEST") || strings.Contains(joined, "dot-buildinfo/v1:") {
			t.Fatalf("build %v must not embed Stamp or DOT_SOURCE_DIGEST (got %q)", b["id"], joined)
		}
	}
}

func TestMiseTOMLStaysSimpleAndStable(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	misePath := filepath.Join(root, "mise.toml")
	mise := testkit.ReadTOMLMap(t, misePath)

	// Keep tasks shell-light and avoid inline env -u or control-flow glue.
	tasksMap, _ := mise["tasks"].(map[string]any)
	shellGlueRe := regexp.MustCompile(`(?:^|[;&|]\s*)(?:eval|for|if|mktemp|trap|while)\b`)
	for name, rawTask := range tasksMap {
		entry, _ := rawTask.(map[string]any)
		for _, cmd := range testkit.TaskRunCommands(entry) {
			if strings.Contains(cmd, "env -u ") {
				t.Fatalf("mise.toml tasks.%s contains inline env -u glue: %q", name, cmd)
			}
			if m := shellGlueRe.FindString(cmd); m != "" {
				t.Fatalf("mise.toml tasks.%s contains shell control/glue %q: %q", name, strings.TrimSpace(m), cmd)
			}
			if strings.Contains(cmd, `="$(`) && strings.Contains(cmd, "&&") {
				t.Fatalf("mise.toml tasks.%s chains shell variable assignment with &&: %q", name, cmd)
			}
		}
	}

	// Bootstrap tasks clear MISE_IGNORED_CONFIG_PATHS declaratively instead of inline env -u prefixes.
	for _, name := range []string{"apply", "full", "install"} {
		entry, _ := tasksMap[name].(map[string]any)
		taskEnv, _ := entry["env"].(map[string]any)
		if v, ok := taskEnv["MISE_IGNORED_CONFIG_PATHS"].(bool); !ok || v {
			t.Fatalf("mise.toml tasks.%s must set env.MISE_IGNORED_CONFIG_PATHS = false, got %#v", name, taskEnv["MISE_IGNORED_CONFIG_PATHS"])
		}
	}

	// Secure task points Trivy at the single canonical template config via scoped task env.
	secureTask, _ := tasksMap["secure"].(map[string]any)
	secureEnv, _ := secureTask["env"].(map[string]any)
	if got, _ := secureEnv["TRIVY_CONFIG"].(string); got != "skills/code-security/templates/trivy.yaml" {
		t.Fatalf("mise.toml tasks.secure env.TRIVY_CONFIG = %q, want canonical trivy template", got)
	}
}
