package workstation_test

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/testkit"
)

var toolSubtableRe = regexp.MustCompile(`^\[tools\.(?:"([^"]+)"|'([^']+)'|([A-Za-z0-9_-]+))\]$`)

func readTOMLMap(tb testing.TB, path string) map[string]any {
	tb.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("read %s: %v", path, err)
	}
	var out map[string]any
	if err := toml.Unmarshal(data, &out); err != nil {
		tb.Fatalf("parse TOML %s: %v", path, err)
	}
	return out
}

func readYAMLMap(tb testing.TB, path string) map[string]any {
	tb.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("read %s: %v", path, err)
	}
	var out map[string]any
	if err := yaml.Unmarshal(data, &out); err != nil {
		tb.Fatalf("parse YAML %s: %v", path, err)
	}
	return out
}

func copyFile(tb testing.TB, src, dst string) {
	tb.Helper()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		tb.Fatalf("mkdir %s: %v", filepath.Dir(dst), err)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		tb.Fatalf("read %s: %v", src, err)
	}
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		tb.Fatalf("write %s: %v", dst, err)
	}
}

func parseTOMLTopLevelKeys(tb testing.TB, path, table string) []string {
	tb.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("read %s: %v", path, err)
	}
	target := "[" + table + "]"
	headerRe := regexp.MustCompile(`^\[` + regexp.QuoteMeta(table) + `\.(?:"([^"]+)"|'([^']+)'|([A-Za-z0-9_.:-]+))\]$`)
	var keys []string
	seen := make(map[string]bool)
	inTable := false
	for raw := range strings.SplitSeq(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if line == target {
			inTable = true
			continue
		}
		if strings.HasPrefix(line, "[") {
			inTable = false
			if m := headerRe.FindStringSubmatch(line); m != nil {
				for _, g := range m[1:] {
					if g != "" && !seen[g] {
						seen[g] = true
						keys = append(keys, g)
						break
					}
				}
			}
			continue
		}
		if inTable {
			k, _, ok := strings.Cut(line, "=")
			if ok {
				name := strings.Trim(strings.TrimSpace(k), `"'`)
				if !seen[name] {
					seen[name] = true
					keys = append(keys, name)
				}
			}
		}
	}
	return keys
}

func parseToolsOrder(text string) (inlineKeys, subtableKeys []string) {
	inTools := false
	for raw := range strings.SplitSeq(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if line == "[tools]" {
			inTools = true
			continue
		}
		if strings.HasPrefix(line, "[") {
			inTools = false
			if m := toolSubtableRe.FindStringSubmatch(line); m != nil {
				for _, g := range m[1:] {
					if g != "" {
						subtableKeys = append(subtableKeys, g)
						break
					}
				}
			}
			continue
		}
		if inTools {
			if k, _, ok := strings.Cut(line, "="); ok {
				inlineKeys = append(inlineKeys, strings.Trim(strings.TrimSpace(k), `"'`))
			}
		}
	}
	return inlineKeys, subtableKeys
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
	sub := filepath.Join(repo, "tests")
	copyFile(t, filepath.Join(root, "dot_config/ruff/ruff.toml"), filepath.Join(repo, "dot_config/ruff/ruff.toml"))
	copyFile(t, filepath.Join(root, "ruff.toml"), filepath.Join(repo, "ruff.toml"))
	copyFile(t, filepath.Join(root, "tests/pyproject.toml"), filepath.Join(sub, "pyproject.toml"))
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
	ruffBin := testkit.VenvBinary(t, "ruff")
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
	proj := readTOMLMap(t, filepath.Join(root, "tests/pyproject.toml"))
	tool, _ := proj["tool"].(map[string]any)
	projUV, _ := tool["uv"].(map[string]any)
	lock := readTOMLMap(t, filepath.Join(root, "tests/uv.lock"))
	lockOpts, ok := lock["options"].(map[string]any)
	if !ok {
		t.Fatalf("tests/uv.lock options must be a map, got %#v", lock["options"])
	}
	wantMap, _ := projUV["exclude-newer-package"].(map[string]any)
	gotMap, _ := lockOpts["exclude-newer-package"].(map[string]any)
	if !maps.Equal(gotMap, wantMap) {
		t.Fatalf("uv.lock exclude-newer-package = %v, want %v", gotMap, wantMap)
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
	if !maps.Equal(skillSpecs, packages) {
		t.Fatalf("skill specs = %v, want %v", slices.Sorted(maps.Keys(skillSpecs)), slices.Sorted(maps.Keys(packages)))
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
			if !strings.Contains(run, "--draft=false") {
				t.Fatalf("gh release edit step must pass --draft=false: %s", run)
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
	var foundPrivacy bool
	for _, raw := range lhJobs {
		j, _ := raw.(map[string]any)
		if j["name"] != "safety checks" {
			continue
		}
		grp, _ := j["group"].(map[string]any)
		subJobs, _ := grp["jobs"].([]any)
		for _, subRaw := range subJobs {
			sj, _ := subRaw.(map[string]any)
			if sj["name"] == "check privacy" {
				run, _ := sj["run"].(string)
				foundPrivacy = strings.Contains(run, "privacy --staged -q ..")
			}
		}
	}
	if !foundPrivacy {
		t.Fatal("lefthook.yml missing check privacy job with --staged -q ..")
	}
}

func compareMiseToolKey(a, b string) int {
	ab := 1
	if strings.Contains(a, ":") {
		ab = 0
	}
	bb := 1
	if strings.Contains(b, ":") {
		bb = 0
	}
	if ab != bb {
		return ab - bb
	}
	return strings.Compare(a, b)
}

func TestMiseToolsAndTasksAreSorted(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	repoMise := filepath.Join(root, "mise.toml")
	repoTools := parseTOMLTopLevelKeys(t, repoMise, "tools")
	if !slices.IsSortedFunc(repoTools, compareMiseToolKey) {
		sorted := slices.Clone(repoTools)
		slices.SortFunc(sorted, compareMiseToolKey)
		t.Fatalf("mise.toml [tools] not sorted:\ngot:  %v\nwant: %v", repoTools, sorted)
	}
	repoTasks := parseTOMLTopLevelKeys(t, repoMise, "tasks")
	if !slices.IsSorted(repoTasks) {
		sorted := slices.Clone(repoTasks)
		slices.Sort(sorted)
		t.Fatalf("mise.toml [tasks] not sorted:\ngot:  %v\nwant: %v", repoTasks, sorted)
	}

	homePath := filepath.Join(root, "dot_config/mise/config.toml")
	homeBytes, err := os.ReadFile(homePath)
	if err != nil {
		t.Fatal(err)
	}
	homeCfg := readTOMLMap(t, homePath)
	homeToolsMap, _ := homeCfg["tools"].(map[string]any)
	inlineKeys, subtableKeys := parseToolsOrder(string(homeBytes))
	inlineSet := make(map[string]bool, len(inlineKeys))
	for _, k := range inlineKeys {
		inlineSet[k] = true
	}
	combined := make(map[string]bool, len(inlineKeys)+len(subtableKeys))
	maps.Copy(combined, inlineSet)
	for _, k := range subtableKeys {
		if inlineSet[k] {
			t.Fatalf("tool %q appears both inline and as subtable", k)
		}
		combined[k] = true
	}
	wantAll := make(map[string]bool, len(homeToolsMap))
	for k := range homeToolsMap {
		wantAll[k] = true
	}
	if !maps.Equal(combined, wantAll) {
		t.Fatalf("parsed tools keys do not match TOML tools keys")
	}
	wantInline := slices.Clone(inlineKeys)
	slices.SortFunc(wantInline, compareMiseToolKey)
	if !slices.Equal(inlineKeys, wantInline) {
		t.Fatalf("home mise inline [tools] not sorted:\ngot:  %v\nwant: %v", inlineKeys, wantInline)
	}
	if !slices.IsSorted(subtableKeys) {
		sorted := slices.Clone(subtableKeys)
		slices.Sort(sorted)
		t.Fatalf("home mise [tools.*] subtables not sorted:\ngot:  %v\nwant: %v", subtableKeys, sorted)
	}
}

func TestGoreleaserLDFlagsMatchBuildinfoVersion(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	buildinfo, err := os.ReadFile(filepath.Join(root, "dot/internal/buildinfo/buildinfo.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(buildinfo), `VersionTarget = "github.com/fmind/dot/dot/internal/buildinfo.Version"`) {
		t.Fatal("buildinfo.go missing expected VersionTarget")
	}
	gr := readYAMLMap(t, filepath.Join(root, ".goreleaser.yaml"))
	builds, _ := gr["builds"].([]any)
	if len(builds) == 0 {
		t.Fatal(".goreleaser.yaml missing builds")
	}
	want := "github.com/fmind/dot/dot/internal/buildinfo.Version={{ .Version }}"
	for _, raw := range builds {
		b, _ := raw.(map[string]any)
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
	if !maps.Equal(discovered, configured) {
		t.Fatalf("discovered = %v, configured = %v", slices.Sorted(maps.Keys(discovered)), slices.Sorted(maps.Keys(configured)))
	}
}
