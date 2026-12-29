package workstation_test

import (
	"os"
	"path/filepath"
	"regexp"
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
		return s == "go -C dot run ./cmd/dot privacy -q .."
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
	if _, ok := tasks["caps"]; ok {
		t.Fatal("go starter must not carry retired tasks.caps")
	}
	entry, _ := tasks["vuln"].(map[string]any)
	wantVuln := "go tool -modfile=tools/govulncheck.mod govulncheck ./..."
	if got, _ := entry["run"].(string); got != wantVuln {
		t.Fatalf("go starter tasks.vuln.run = %q, want %q", got, wantVuln)
	}
	upgradeRuns := taskRunStrings(t, goTmplMise, "upgrade")
	wantUpgrade := "go get -modfile=tools/govulncheck.mod -u tool"
	if !slices.Contains(upgradeRuns, wantUpgrade) {
		t.Fatalf("go starter tasks.upgrade missing %q: %v", wantUpgrade, upgradeRuns)
	}
	for _, cmd := range upgradeRuns {
		if strings.Contains(cmd, "capslock") {
			t.Fatalf("go starter tasks.upgrade must not reference capslock: %q", cmd)
		}
	}
}

func parseMiseTOMLOrdering(raw string) (varsKeys, toolKeys, taskNames []string) {
	section := ""
	for line := range strings.SplitSeq(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			header := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
			section = header
			if rest, ok := strings.CutPrefix(header, "tasks."); ok && !strings.Contains(rest, ".") {
				taskNames = append(taskNames, strings.Trim(rest, `"`))
			}
			continue
		}
		if section != "vars" && section != "tools" {
			continue
		}
		lhs, _, ok := strings.Cut(trimmed, "=")
		if !ok {
			continue
		}
		key := strings.Trim(strings.TrimSpace(lhs), `"`)
		if section == "vars" {
			varsKeys = append(varsKeys, key)
		} else {
			toolKeys = append(toolKeys, key)
		}
	}
	return varsKeys, toolKeys, taskNames
}

func taskCommands(entry map[string]any) []string {
	switch v := entry["run"].(type) {
	case string:
		return []string{v}
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			switch elem := item.(type) {
			case string:
				out = append(out, elem)
			case map[string]any:
				if par, ok := elem["parallel"].([]any); ok {
					for _, p := range par {
						if s, ok := p.(string); ok {
							out = append(out, s)
						}
					}
				}
			}
		}
		return out
	default:
		return nil
	}
}

func TestMiseTOMLStaysSimpleAndStable(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	misePath := filepath.Join(root, "mise.toml")
	rawBytes, err := os.ReadFile(misePath)
	if err != nil {
		t.Fatal(err)
	}
	raw := string(rawBytes)
	mise := readTOMLMap(t, misePath)

	// Keep [vars] (when present), [tools], and [tasks.*] sorted alphabetically.
	varsOrder, toolsOrder, tasksOrder := parseMiseTOMLOrdering(raw)
	for name, list := range map[string][]string{"tools": toolsOrder, "tasks": tasksOrder} {
		if len(list) == 0 {
			t.Fatalf("mise.toml missing [%s] entries", name)
		}
		if !slices.IsSorted(list) {
			want := slices.Clone(list)
			slices.Sort(want)
			t.Fatalf("mise.toml [%s] entries not sorted (-want +got):\n%s", name, cmp.Diff(want, list))
		}
	}
	if len(varsOrder) > 0 && !slices.IsSorted(varsOrder) {
		want := slices.Clone(varsOrder)
		slices.Sort(want)
		t.Fatalf("mise.toml [vars] entries not sorted (-want +got):\n%s", cmp.Diff(want, varsOrder))
	}

	// Keep [vars] limited to values reused across multiple task commands.
	varsMap, _ := mise["vars"].(map[string]any)
	for key := range varsMap {
		ref := "{{vars." + key + "}}"
		if count := strings.Count(raw, ref); count < 2 {
			t.Fatalf("mise.toml vars.%s referenced %d time(s) (want >= 2; keep single-use config on the task)", key, count)
		}
	}

	// Keep tasks shell-light and bounded; put multi-step helpers in .mise/tasks/.
	tasksMap, _ := mise["tasks"].(map[string]any)
	shellGlueRe := regexp.MustCompile(`(?:^|[;&|]\s*)(?:eval|for|if|mktemp|trap|while)\b`)
	for name, rawTask := range tasksMap {
		entry, _ := rawTask.(map[string]any)
		cmds := taskCommands(entry)
		if len(cmds) > 12 {
			t.Fatalf("mise.toml tasks.%s has %d commands (max 12; move orchestration into .mise/tasks/)", name, len(cmds))
		}
		for _, cmd := range cmds {
			if strings.Contains(cmd, "env -u ") {
				t.Fatalf("mise.toml tasks.%s contains inline env -u glue (move into .mise/tasks/): %q", name, cmd)
			}
			if m := shellGlueRe.FindString(cmd); m != "" {
				t.Fatalf("mise.toml tasks.%s contains shell control/glue %q (move into .mise/tasks/): %q", name, strings.TrimSpace(m), cmd)
			}
			if strings.Contains(cmd, `="$(`) && strings.Contains(cmd, "&&") {
				t.Fatalf("mise.toml tasks.%s chains shell variable assignment with && (move into .mise/tasks/): %q", name, cmd)
			}
		}
	}

	// Multi-step build, deploy, and upgrade helpers live as executable mise file tasks under .mise/tasks/.
	for _, script := range []string{"build.sh", "deploy.sh", "upgrade.sh"} {
		info, serr := os.Stat(filepath.Join(root, ".mise", "tasks", script))
		if serr != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
			t.Fatalf("expected executable .mise/tasks/%s: err=%v", script, serr)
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
	if got, _ := secureEnv["TRIVY_CONFIG"].(string); got != "skills/code-security/references/trivy/templates/trivy.yaml" {
		t.Fatalf("mise.toml tasks.secure env.TRIVY_CONFIG = %q, want canonical trivy template", got)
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
