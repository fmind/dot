package skills_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestRepoCoreMiseTemplateValidates(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	cfg := testkit.ReadTOMLMap(t, filepath.Join(root, repoCoreMiseTemplate))
	if _, hasMinVer := cfg["min_version"]; hasMinVer {
		t.Fatal("repo-core.toml must omit min_version for template durability")
	}

	mise := testkit.RequireNativeBinary(t, "mise")
	tmp := t.TempDir()
	testkit.CopyFile(t, filepath.Join(root, repoCoreMiseTemplate), filepath.Join(tmp, "mise.toml"))
	env := []string{
		"PATH=" + filepath.Dir(mise) + string(os.PathListSeparator) + "/usr/bin:/bin",
		"HOME=" + tmp,
		"MISE_CONFIG_DIR=" + filepath.Join(tmp, "config"),
		"MISE_STATE_DIR=" + filepath.Join(tmp, "mise-state"),
		"MISE_TRUSTED_CONFIG_PATHS=" + tmp,
	}
	if res := runStarterCmd(t, tmp, env, "mise", "tasks", "validate"); res.ExitCode != 0 {
		t.Fatalf("repo-core mise tasks validate failed: %s%s", res.Stdout, res.Stderr)
	}
}

func TestStarterTOMLTemplatesParseAfterSubstitution(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	repl := map[string]string{
		"<owner>":              "example",
		"<slug>":               "starter-app",
		"<package>":            "starter_app",
		"<description>":        "Starter project",
		"<holder>":             "Fixture Author",
		"<year>":               "2026",
		"<python_major_minor>": "3.15",
		"<audience>":           "engineers",
		"<achieve an outcome>": "ship cleanly",
		"<expected output>":    "0.1.0",
	}
	for _, rel := range []string{
		"skills/mise/templates/lychee.toml",
		"skills/mise/templates/typos.toml",
		"skills/python/templates/pyproject.toml.template",
		"skills/docs/templates/site/zensical.toml",
	} {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for k, v := range repl {
			text = strings.ReplaceAll(text, k, v)
		}
		var parsed map[string]any
		if err := toml.Unmarshal([]byte(text), &parsed); err != nil || len(parsed) == 0 {
			t.Fatalf("%s failed to parse: %v", rel, err)
		}
	}
}

func TestGoGolangciTemplateConfigVerifies(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	gci := testkit.RequireNativeBinary(t, "golangci-lint")
	cfgBytes, err := os.ReadFile(filepath.Join(root, "skills/go/templates/golangci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(cfgBytes), "<import_path>") {
		t.Fatal("golangci.yml template must not contain <import_path>")
	}
	writeFile(t, tmp, ".golangci.yml", string(cfgBytes))
	env := []string{
		"PATH=" + filepath.Dir(gci) + string(os.PathListSeparator) + "/usr/bin:/bin",
		"HOME=" + tmp,
	}
	if res := runStarterCmd(t, tmp, env, "golangci-lint", "config", "verify"); res.ExitCode != 0 {
		t.Fatalf("golangci-lint config verify failed: %s%s", res.Stdout, res.Stderr)
	}
}

func TestStarterLefthookTemplateValidates(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	lefthook := testkit.RequireNativeBinary(t, "lefthook")
	tmp := t.TempDir()
	testkit.CopyFile(t, filepath.Join(root, canonicalLefthookTemplate), filepath.Join(tmp, "lefthook.yml"))
	env := testkit.CleanGitEnv(tmp, filepath.Dir(lefthook)+string(os.PathListSeparator)+"/usr/bin:/bin")
	if res := runStarterCmd(t, tmp, env, "git", "init", "-q"); res.ExitCode != 0 {
		t.Fatalf("git init failed: %s", res.Stderr)
	}
	if res := runStarterCmd(t, tmp, env, lefthook, "validate"); res.ExitCode != 0 {
		t.Fatalf("canonical lefthook validate failed: %s%s", res.Stdout, res.Stderr)
	}
}

func TestGoDockerfileStarterPassesTrivyConfig(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	raw, err := os.ReadFile(filepath.Join(root, "skills/infra/templates/Dockerfile.go"))
	if err != nil {
		t.Fatal(err)
	}
	df := writeFile(t, tmp, "Dockerfile", strings.ReplaceAll(string(raw), "<slug>", "starter-go"))
	trivy := testkit.RequireNativeBinary(t, "trivy")
	cacheDir := sharedTrivyCache
	if cacheDir == "" {
		cacheDir = filepath.Join(tmp, "trivy-cache")
	}
	env := testkit.BaseEnv(t, tmp, "TRIVY_CACHE_DIR="+cacheDir)
	res := testkit.Run(t, testkit.RunOpts{Dir: tmp, Env: env}, trivy,
		"--quiet",
		"--config", filepath.Join(root, "skills/code-security/templates/trivy.yaml"),
		"config",
		"--skip-check-update",
		"--severity", "MEDIUM,HIGH,CRITICAL",
		df,
	)
	if res.ExitCode != 0 {
		t.Fatalf("trivy config failed (exit %d):\nstdout:\n%s\nstderr:\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}

func TestPythonDockerfileAndComposePassTrivyConfig(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	dfRaw, err := os.ReadFile(filepath.Join(root, "skills/infra/templates/Dockerfile.python"))
	if err != nil {
		t.Fatal(err)
	}
	composeRaw, err := os.ReadFile(filepath.Join(root, "skills/infra/templates/compose.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	df := writeFile(t, tmp, "Dockerfile", strings.ReplaceAll(string(dfRaw), "<slug>", "starter-py"))
	writeFile(t, tmp, "compose.yaml", string(composeRaw))
	trivy := testkit.RequireNativeBinary(t, "trivy")
	cacheDir := sharedTrivyCache
	if cacheDir == "" {
		cacheDir = filepath.Join(tmp, "trivy-cache")
	}
	env := testkit.BaseEnv(t, tmp, "TRIVY_CACHE_DIR="+cacheDir)
	res := testkit.Run(t, testkit.RunOpts{Dir: tmp, Env: env}, trivy,
		"--quiet",
		"--config", filepath.Join(root, "skills/code-security/templates/trivy.yaml"),
		"config",
		"--skip-check-update",
		"--severity", "MEDIUM,HIGH,CRITICAL",
		tmp,
	)
	if res.ExitCode != 0 {
		t.Fatalf("trivy config failed in %s (exit %d):\nstdout:\n%s\nstderr:\n%s", filepath.Base(df), res.ExitCode, res.Stdout, res.Stderr)
	}
}

func TestGoReleaserTemplatePassesCheck(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	goreleaser := testkit.RequireNativeBinary(t, "goreleaser")
	tmp := t.TempDir()
	raw, err := os.ReadFile(filepath.Join(root, "skills/go/templates/goreleaser.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	rendered := strings.ReplaceAll(string(raw), "<slug>", "starter-go")
	rendered = strings.ReplaceAll(rendered, "<owner>", "example")
	rendered = strings.ReplaceAll(rendered, "<description>", "Starter Go CLI")
	cfg := writeFile(t, tmp, ".goreleaser.yaml", rendered)
	writeFile(t, tmp, "LICENSE", "MIT\n")
	writeFile(t, tmp, "README.md", "# Starter\n")
	gitEnv := testkit.CleanGitEnv(tmp, filepath.Dir(goreleaser)+string(os.PathListSeparator)+"/usr/bin:/bin")
	if res := runStarterCmd(t, tmp, gitEnv, "git", "init", "-q"); res.ExitCode != 0 {
		t.Fatalf("git init failed: %s", res.Stderr)
	}
	if res := runStarterCmd(t, tmp, gitEnv, "git", "remote", "add", "origin", "https://github.com/example/starter-go.git"); res.ExitCode != 0 {
		t.Fatalf("git remote add failed: %s", res.Stderr)
	}
	res := testkit.Run(t, testkit.RunOpts{Dir: tmp, Env: gitEnv}, goreleaser, "check", "-f", cfg)
	if res.ExitCode != 0 {
		t.Fatalf("goreleaser check failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}

func TestGitHubConfigTemplatesPassArbitre(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	arbitre := testkit.RequireNativeBinary(t, "arbitre")

	// 1. Validate raw arbitre.yaml + dependabot.yml templates strictly against pinned repo ci.yml.
	strictDir := t.TempDir()
	testkit.CopyFile(t, filepath.Join(root, "skills/github/templates/arbitre.yaml"), filepath.Join(strictDir, "arbitre.yaml"))
	testkit.CopyFile(t, filepath.Join(root, "skills/github/templates/dependabot.yml"), filepath.Join(strictDir, ".github/dependabot.yml"))
	testkit.CopyFile(t, filepath.Join(root, ".github/workflows/ci.yml"), filepath.Join(strictDir, ".github/workflows/ci.yml"))
	gitEnv := testkit.CleanGitEnv(strictDir, filepath.Dir(arbitre)+string(os.PathListSeparator)+"/usr/bin:/bin")
	if res := runStarterCmd(t, strictDir, gitEnv, "git", "init", "-q"); res.ExitCode != 0 {
		t.Fatalf("git init failed: %s", res.Stderr)
	}
	if res := runStarterCmd(t, strictDir, gitEnv, arbitre); res.ExitCode != 0 {
		t.Fatalf("arbitre failed on strict config templates (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}

	// 2. Validate all structure-only skill workflow templates and dependabot.yml against ci-go.yml.
	tmplDir := t.TempDir()
	cfgPath := writeStructureOnlyArbitreConfig(t, root, filepath.Join(tmplDir, "arbitre.yaml"))
	testkit.CopyFile(t, filepath.Join(root, "skills/github/templates/dependabot.yml"), filepath.Join(tmplDir, ".github/dependabot.yml"))
	testkit.CopyFile(t, filepath.Join(root, "skills/github/templates/workflows/ci-go.yml"), filepath.Join(tmplDir, ".github/workflows/ci.yml"))
	var templates int
	for _, abs := range testkit.WorkflowPaths(t) {
		rel, err := filepath.Rel(root, abs)
		if err != nil {
			t.Fatal(err)
		}
		slash := filepath.ToSlash(rel)
		if !strings.HasPrefix(slash, "skills/") {
			continue
		}
		templates++
		if slash == "skills/github/templates/workflows/ci-go.yml" {
			continue
		}
		dstName := strings.ReplaceAll(strings.TrimPrefix(slash, "skills/"), "/", "-")
		testkit.CopyFile(t, abs, filepath.Join(tmplDir, ".github/workflows", dstName))
	}
	if templates == 0 {
		t.Fatal("expected at least one skill workflow template")
	}
	tmplEnv := testkit.CleanGitEnv(tmplDir, filepath.Dir(arbitre)+string(os.PathListSeparator)+"/usr/bin:/bin")
	if res := runStarterCmd(t, tmplDir, tmplEnv, "git", "init", "-q"); res.ExitCode != 0 {
		t.Fatalf("git init failed: %s", res.Stderr)
	}
	if res := runStarterCmd(t, tmplDir, tmplEnv, arbitre, "--config-file", cfgPath); res.ExitCode != 0 {
		t.Fatalf("arbitre failed on structure-only templates (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}
