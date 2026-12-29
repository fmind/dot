package workstation_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/buildinfo"
	"github.com/fmind/dot/dot/internal/repocheck"
	"github.com/fmind/dot/dot/internal/testkit"
)

func readTOMLMap(tb testing.TB, path string) map[string]any {
	tb.Helper()
	return testkit.ReadTOMLMap(tb, path)
}

func readYAMLMap(tb testing.TB, path string) map[string]any {
	tb.Helper()
	return testkit.ReadYAMLMap(tb, path)
}

func copyFile(tb testing.TB, src, dst string) {
	tb.Helper()
	testkit.CopyFile(tb, src, dst)
}

func TestRuffCacheLivesOutsideChezmoiSourceTree(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	ruffCfg := readTOMLMap(t, filepath.Join(root, "ruff.toml"))
	cacheDir, ok := ruffCfg["cache-dir"].(string)
	if !ok || !strings.HasPrefix(cacheDir, "~/") {
		t.Fatalf("expected cache-dir starting with ~/, got %#v", ruffCfg["cache-dir"])
	}

	tmp := t.TempDir()
	repo := filepath.Join(tmp, "chezmoi")
	sub := filepath.Join(repo, "sub")
	copyFile(t, filepath.Join(root, "dot_config/ruff/ruff.toml"), filepath.Join(repo, "dot_config/ruff/ruff.toml"))
	copyFile(t, filepath.Join(root, "ruff.toml"), filepath.Join(repo, "ruff.toml"))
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
	uvCfg := readTOMLMap(t, filepath.Join(root, "dot_config/uv/uv.toml"))
	for _, forbidden := range []string{"exclude-newer", "exclude-newer-package"} {
		if _, exists := uvCfg[forbidden]; exists {
			t.Fatalf("dot_config/uv/uv.toml must not contain %q", forbidden)
		}
	}
}

func TestRepositorySkillsSyncDirectlyWithoutChezmoiLinkTemplates(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	for _, forbidden := range []string{".chezmoitemplates", "dot_agents/skills"} {
		if _, err := os.Stat(filepath.Join(root, forbidden)); err == nil {
			t.Fatalf("forbidden path still exists: %s", forbidden)
		}
	}
	matches, err := filepath.Glob(filepath.Join(root, "skills", "*", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	packages := make(map[string]bool, len(matches))
	for _, m := range matches {
		packages[filepath.Base(filepath.Dir(m))] = true
	}
	if len(packages) == 0 {
		t.Fatal("expected at least one skill package")
	}
	dot := testkit.DotBinary(t)
	res := testkit.Run(t, testkit.RunOpts{
		Env: []string{"HOME=" + t.TempDir(), "PATH=/usr/bin:/bin", "NO_COLOR=1"},
	}, dot, "sync", "--source", root, "--check")
	if res.ExitCode != 0 && res.ExitCode != 1 {
		t.Fatalf("dot sync --check exit %d: %s", res.ExitCode, res.Stderr)
	}
	skillSpecs := make(map[string]bool)
	for line := range strings.SplitSeq(res.Stdout, "\n") {
		const marker = "/.agents/skills/"
		_, after, ok := strings.Cut(line, marker)
		if !ok {
			continue
		}
		name, _, _ := strings.Cut(after, ":")
		if name != "" {
			skillSpecs[strings.TrimSpace(name)] = true
		}
	}
	if diff := cmp.Diff(packages, skillSpecs); diff != "" {
		t.Fatalf("skill specs mismatch (-want +got):\n%s", diff)
	}
}

func TestCDWorkflowAndPrivacyRootInvariants(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	cd := readYAMLMap(t, filepath.Join(root, ".github/workflows/cd.yml"))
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
		if strings.Contains(run, "source-digest") || strings.Contains(run, "DOT_SOURCE_DIGEST") {
			t.Fatalf("cd.yml must not compute DOT_SOURCE_DIGEST: %s", run)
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
	if withCfg["install_args"] != "--locked -- gh go goreleaser" {
		t.Fatalf("jdx/mise-action install_args = %v, want %q", withCfg["install_args"], "--locked -- gh go goreleaser")
	}
	if cache, ok := withCfg["cache"].(bool); !ok || cache {
		t.Fatalf("jdx/mise-action cache = %v, want false", withCfg["cache"])
	}
	if _, hasVersion := withCfg["version"]; hasVersion {
		t.Fatal("jdx/mise-action must not pin version in cd.yml")
	}
	if uploadIdx < 0 || attestIdx < 0 || publishIdx < 0 || uploadIdx >= attestIdx || attestIdx >= publishIdx {
		t.Fatalf("expected upload (%d) < attest (%d) < publish (%d)", uploadIdx, attestIdx, publishIdx)
	}

	miseCfg := readTOMLMap(t, filepath.Join(root, "mise.toml"))
	tasksMap, _ := miseCfg["tasks"].(map[string]any)
	checkSec, _ := tasksMap["check:security"].(map[string]any)
	secRuns, _ := checkSec["run"].([]any)
	if !slices.ContainsFunc(secRuns, func(v any) bool {
		s, _ := v.(string)
		return s == "{{vars.tasks_bin}} check privacy"
	}) {
		t.Fatalf("check:security missing privacy check: %v", secRuns)
	}

	lh := readYAMLMap(t, filepath.Join(root, "lefthook.yml"))
	preCommit, _ := lh["pre-commit"].(map[string]any)
	lhJobs, _ := preCommit["jobs"].([]any)
	var foundPrivacy, checksParallel bool
	for _, raw := range lhJobs {
		j, _ := raw.(map[string]any)
		if j["name"] == "format" {
			grp, _ := j["group"].(map[string]any)
			subJobs, _ := grp["jobs"].([]any)
			for _, subRaw := range subJobs {
				sj, _ := subRaw.(map[string]any)
				if sj["name"] == "Go templates" {
					t.Fatal("lefthook.yml must not carry dead Go templates job")
				}
			}
			continue
		}
		if j["name"] != "check" {
			continue
		}
		grp, _ := j["group"].(map[string]any)
		checksParallel, _ = grp["parallel"].(bool)
		subJobs, _ := grp["jobs"].([]any)
		for _, subRaw := range subJobs {
			sj, _ := subRaw.(map[string]any)
			if sj["name"] == "privacy" {
				run, _ := sj["run"].(string)
				foundPrivacy = strings.Contains(run, "privacy --staged -q ..")
			}
		}
	}
	if !checksParallel {
		t.Fatal("lefthook.yml check group must set parallel: true")
	}
	if !foundPrivacy {
		t.Fatal("lefthook.yml missing privacy job with --staged -q ..")
	}
	prePush, _ := lh["pre-push"].(map[string]any)
	if piped, _ := prePush["piped"].(bool); !piped {
		t.Fatalf("lefthook.yml pre-push must set piped: true: %v", prePush)
	}
	ppJobs, _ := prePush["jobs"].([]any)
	if len(ppJobs) != 2 {
		t.Fatalf("lefthook.yml pre-push jobs len = %d, want 2: %v", len(ppJobs), ppJobs)
	}
	pp0, _ := ppJobs[0].(map[string]any)
	pp1, _ := ppJobs[1].(map[string]any)
	if pp0["name"] != "check" || pp0["run"] != "mise run check" || pp1["name"] != "test" || pp1["run"] != "mise run test" {
		t.Fatalf("lefthook.yml bad pre-push jobs: %v", ppJobs)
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
	if want := modPath + "/internal/buildinfo.Version"; buildinfo.VersionTarget != want {
		t.Fatalf("buildinfo.VersionTarget = %q, want %q", buildinfo.VersionTarget, want)
	}
	gr := readYAMLMap(t, filepath.Join(root, ".goreleaser.yaml"))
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

func TestWorkflowTemplatesVarCoversEverySkillWorkflowTemplate(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	skillsDir := filepath.Join(root, "skills")
	discovered := make(map[string]bool)
	err := filepath.WalkDir(skillsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		ext := filepath.Ext(path)
		if ext != ".yml" && ext != ".yaml" {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if !slices.Contains(strings.Split(filepath.ToSlash(rel), "/"), "templates") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var doc map[string]any
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return nil //nolint:nilerr // non-YAML or malformed snippet skipped unless valid workflow mapping.
		}
		_, hasJobs := doc["jobs"]
		_, hasOn := doc["on"]
		_, hasTrue := doc["true"]
		if hasJobs && (hasOn || hasTrue) {
			discovered[filepath.ToSlash(rel)] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	configured := make(map[string]bool)
	for _, wf := range testkit.WorkflowPaths(t) {
		rel, err := filepath.Rel(root, wf)
		if err != nil {
			t.Fatal(err)
		}
		slash := filepath.ToSlash(rel)
		if strings.HasPrefix(slash, "skills/") {
			configured[slash] = true
		}
	}
	if diff := cmp.Diff(configured, discovered); diff != "" {
		t.Fatalf("discovered vs configured mismatch (-want +got):\n%s", diff)
	}
}

func taskRunStrings(tb testing.TB, mise map[string]any, task string) []string {
	tb.Helper()
	tasks, _ := mise["tasks"].(map[string]any)
	entry, _ := tasks[task].(map[string]any)
	rawRun, _ := entry["run"].([]any)
	out := make([]string, 0, len(rawRun))
	for _, item := range rawRun {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		tb.Fatalf("mise.toml task %q has no string run commands", task)
	}
	return out
}

func TestGoStarterTemplateIsolatesAuditTools(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	goTmplMise := readTOMLMap(t, filepath.Join(root, "skills/go/references/foundation/templates/mise.toml"))
	if vars, hasVars := goTmplMise["vars"].(map[string]any); hasVars {
		for _, dead := range []string{"capslock_version", "govulncheck_version"} {
			if _, ok := vars[dead]; ok {
				t.Fatalf("skills/go/references/foundation/templates/mise.toml must not carry unused vars.%s", dead)
			}
		}
	}
	tasks, _ := goTmplMise["tasks"].(map[string]any)
	for name, want := range map[string]string{
		"caps": "go tool -modfile=tools/capslock.mod capslock -packages=./...",
		"vuln": "go tool -modfile=tools/govulncheck.mod govulncheck ./...",
	} {
		entry, _ := tasks[name].(map[string]any)
		if got, _ := entry["run"].(string); got != want {
			t.Fatalf("go starter tasks.%s.run = %q, want %q", name, got, want)
		}
	}
	upgradeRuns := taskRunStrings(t, goTmplMise, "upgrade")
	for _, want := range []string{
		"go get -modfile=tools/capslock.mod -u tool",
		"go get -modfile=tools/govulncheck.mod -u tool",
	} {
		if !slices.Contains(upgradeRuns, want) {
			t.Fatalf("go starter tasks.upgrade missing %q: %v", want, upgradeRuns)
		}
	}
}

func TestDotProductionGoHasNoUnannotatedDynamicMaps(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	violations, err := repocheck.CheckDynamicMaps(filepath.Join(root, "dot"))
	if err != nil {
		t.Fatalf("CheckDynamicMaps(dot): %v", err)
	}
	if len(violations) > 0 {
		t.Fatalf("found %d unannotated dynamic map(s): %+v", len(violations), violations)
	}
}

func TestEmbeddedReviewSchemaIsSingleSourced(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	embedded, err := os.ReadFile(filepath.Join(root, "dot/internal/review/review.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(embedded, &doc); err != nil {
		t.Fatalf("embedded review.schema.json is invalid JSON: %v", err)
	}
	dup := filepath.Join(root, "skills/agent-harnesses/references/headless-review/references/review.schema.json")
	if _, err := os.Stat(dup); err == nil {
		t.Fatalf("duplicate schema must remain removed: %s", dup)
	}
}

func TestMiseCheckChezmoiDelegatesFishCheckToTasks(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	mise := readTOMLMap(t, filepath.Join(root, "mise.toml"))
	runs := taskRunStrings(t, mise, "check:chezmoi")
	if !slices.Contains(runs, "{{vars.tasks_bin}} check fish") {
		t.Fatalf("mise.toml check:chezmoi missing tasks check fish: %v", runs)
	}
}
