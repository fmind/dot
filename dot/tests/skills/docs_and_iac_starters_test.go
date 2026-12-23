//go:build starter

package skills_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func pythonMajorMinor(tb testing.TB) string {
	tb.Helper()
	py := testkit.RequireNativeBinary(tb, "python3")
	res := testkit.Run(tb, testkit.RunOpts{}, py, "-I", "-c", "import sys; print(f'{sys.version_info.major}.{sys.version_info.minor}')")
	if res.ExitCode != 0 {
		tb.Fatalf("detect python version: %s", res.Stderr)
	}
	return strings.TrimSpace(res.Stdout)
}

func TestStandaloneZensicalDocsStarterBuildsStrictly(t *testing.T) {
	t.Parallel()
	testkit.AcquireHeavy(t)
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	site := filepath.Join(tmp, "docs-starter")
	if err := os.MkdirAll(site, 0o755); err != nil {
		t.Fatal(err)
	}
	env := pythonStarterEnv(t, tmp)
	runStarterOK(t, site, env, nil, 0, "git", "init", "-q", "-b", "main")

	repl := map[string]string{
		"<owner>":              "example",
		"<slug>":               "starter-docs",
		"<package>":            "starter-docs",
		"<description>":        "Starter documentation site",
		"<holder>":             "Fixture Author",
		"<year>":               "2026",
		"<audience>":           "engineers",
		"<achieve an outcome>": "ship verified documentation",
		"<expected output>":    "0.1.0",
	}
	tplDir := filepath.Join(root, "skills/docs/references/site/templates")
	ver := pythonMajorMinor(t)
	writeFile(t, site, "pyproject.toml", "[project]\nname = \"starter-docs\"\nversion = \"0.1.0\"\nrequires-python = \">="+ver+"\"\n[dependency-groups]\ndev = [\"zensical>=0.1.7,<0.2\"]\n[tool.uv]\npackage = false\npreview-features = [\"audit-command\", \"malware-check\"]\nexclude-newer = \"2d\"\n")
	writeFile(t, site, ".python-version", ver+"\n")
	writeFile(t, site, "zensical.toml", renderTemplate(t, "skills/docs/references/site/templates/zensical.toml", repl))
	writeFile(t, site, "docs/index.md", renderTemplate(t, "skills/docs/references/site/templates/index.md", repl))
	copyFile(t, filepath.Join(tplDir, "lesson.md"), filepath.Join(site, "docs/guides/lesson.md"))
	copyFile(t, filepath.Join(tplDir, "abbreviations.md"), filepath.Join(site, "includes/abbreviations.md"))
	writeFile(t, site, "docs/stylesheets/fmind.css", ":root { --md-primary-fg-color: #174ea6; }\n")
	writeFile(t, site, ".gitignore", "site/\n.cache/\n.venv/\n")
	copyFile(t, filepath.Join(tplDir, "mise.toml"), filepath.Join(site, "mise.toml"))
	copyFile(t, filepath.Join(tplDir, "lefthook.yml"), filepath.Join(site, "lefthook.yml"))
	copyFile(t, filepath.Join(root, "skills/mise/templates/dprint.jsonc"), filepath.Join(site, "dprint.jsonc"))
	copyFile(t, filepath.Join(tplDir, "typos.toml"), filepath.Join(site, ".typos.toml"))
	writeFile(t, site, ".betterleaks.toml", renderTemplate(t, "skills/code-security/templates/betterleaks.toml", repl))
	copyFile(t, filepath.Join(root, "skills/github/templates/arbitre.yaml"), filepath.Join(site, ".github/arbitre.yaml"))
	depBytes, err := os.ReadFile(filepath.Join(root, "skills/github/templates/dependabot.yml"))
	if err != nil {
		t.Fatal(err)
	}
	depHead, _, _ := strings.Cut(string(depBytes), "\n  - package-ecosystem: uv\n")
	writeFile(t, site, ".github/dependabot.yml", depHead+"\n")
	copyFile(t, filepath.Join(tplDir, "docs.yml"), filepath.Join(site, ".github/workflows/docs.yml"))

	runStarterOK(t, site, env, nil, 0, "uv", "lock")
	runStarterOK(t, site, env, nil, 0, "uv", "sync", "--locked")
	runStarterOK(t, site, env, nil, 0, "uv", "run", "--locked", "zensical", "build", "--clean", "--strict")
	for _, out := range []string{"site/index.html", "site/llms.txt"} {
		if _, err := os.Stat(filepath.Join(site, out)); err != nil {
			t.Fatalf("missing %s: %v", out, err)
		}
	}
	runStarterOK(t, site, env, nil, 0, "dprint", "check")
	runStarterOK(t, site, env, nil, 0, "lefthook", "validate")
	runStarterOK(t, site, env, nil, 0, "lychee", "--offline", "--include-fragments", "--no-progress", "--extensions", "md", ".")
	runStarterOK(t, site, env, nil, 0, "typos")
	runStarterOK(t, site, env, nil, 0, "arbitre", "--strict-exit")
	runStarterOK(t, site, env, nil, 0, "betterleaks", "fs", ".", "--config", ".betterleaks.toml", "--redact=100", "--no-banner")
}

func TestOpenTofuStarterValidates(t *testing.T) {
	t.Parallel()
	testkit.AcquireHeavy(t)
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	iac := filepath.Join(tmp, "iac")
	if err := os.MkdirAll(iac, 0o755); err != nil {
		t.Fatal(err)
	}
	env := pythonStarterEnv(t, tmp)
	runStarterOK(t, iac, env, nil, 0, "git", "init", "-q", "-b", "main")

	repl := map[string]string{
		"<slug>":    "demo-svc",
		"<project>": "demo-proj-123",
		"<region>":  "europe-west1",
		"<holder>":  "Fixture Author",
		"<year>":    "2026",
	}
	iacTpl := filepath.Join(root, "skills/infra/references/opentofu/templates")
	fileMap := map[string]string{
		"README.md":                "README.md",
		"tofu.yml":                 ".github/workflows/tofu.yml",
		"versions.tf":              "versions.tf",
		"main.tf":                  "main.tf",
		"variables.tf":             "variables.tf",
		"outputs.tf":               "outputs.tf",
		"terraform.example.tfvars": "terraform.example.tfvars",
		"main.tftest.hcl":          "tests/main.tftest.hcl",
		"tflint.hcl":               ".tflint.hcl",
		"terraform-docs.yml":       ".terraform-docs.yml",
		"gitignore":                ".gitignore",
		"lefthook.yml":             "lefthook.yml",
		"mise.toml":                "mise.toml",
	}
	for src, dst := range fileMap {
		data, err := os.ReadFile(filepath.Join(iacTpl, src))
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		for k, v := range repl {
			text = strings.ReplaceAll(text, k, v)
		}
		writeFile(t, iac, dst, text)
	}
	writeFile(t, iac, "LICENSE", renderTemplate(t, "skills/github/references/project-license/templates/PROPRIETARY", repl))
	copyFile(t, filepath.Join(root, "skills/code-security/references/trivy/templates/trivy.yaml"), filepath.Join(iac, "trivy.yaml"))
	copyFile(t, filepath.Join(root, "skills/mise/templates/dprint.jsonc"), filepath.Join(iac, "dprint.jsonc"))
	writeFile(t, iac, ".betterleaks.toml", renderTemplate(t, "skills/code-security/templates/betterleaks.toml", repl))
	copyFile(t, filepath.Join(root, "skills/github/templates/arbitre.yaml"), filepath.Join(iac, ".github/arbitre.yaml"))
	depBytes, err := os.ReadFile(filepath.Join(root, "skills/github/templates/dependabot.yml"))
	if err != nil {
		t.Fatal(err)
	}
	depHead, _, _ := strings.Cut(string(depBytes), "\n  - package-ecosystem: uv\n")
	writeFile(t, iac, ".github/dependabot.yml", depHead+"\n")

	_, hasTofu := testkit.NativeBinary("tofu")
	_, hasTFDocs := testkit.NativeBinary("terraform-docs")
	_, hasTFLint := testkit.NativeBinary("tflint")

	if hasTofu {
		runStarterOK(t, iac, env, nil, 0, "tofu", "fmt", "-check", "-recursive")
	}
	runStarterOK(t, iac, env, nil, 0, "arbitre", "--strict-exit")
	if hasTFDocs {
		runStarterOK(t, iac, env, nil, 0, "terraform-docs", ".")
		runStarterOK(t, iac, env, nil, 0, "dprint", "fmt", "README.md")
	}
	runStarterOK(t, iac, env, nil, 0, "dprint", "check")
	runStarterOK(t, iac, env, nil, 0, "lefthook", "validate")
	runStarterOK(t, iac, env, nil, 0, "lychee", "--offline", "--include-fragments", "--no-progress", "--extensions", "md", ".")
	runStarterOK(t, iac, env, nil, 0, "typos", "--config", filepath.Join(root, "skills/docs/references/site/templates/typos.toml"))
	runStarterOK(t, iac, env, nil, 0, "trivy", "--config", "trivy.yaml", "config", "--tf-vars", "terraform.example.tfvars", ".")
	if hasTofu {
		runStarterOK(t, iac, env, nil, 0, "tofu", "init", "-backend=false", "-input=false")
	}
	runStarterOK(t, iac, env, nil, 0, "betterleaks", "fs", ".", "--config", ".betterleaks.toml", "--redact=100", "--no-banner")
	if hasTofu {
		runStarterOK(t, iac, env, nil, 0, "tofu", "validate")
	}
	if hasTFLint {
		var tflintExtra []string
		if tok := os.Getenv("GITHUB_TOKEN"); tok != "" {
			tflintExtra = append(tflintExtra, "GITHUB_TOKEN="+tok)
		}
		tflintCfg := "--config=" + filepath.Join(iac, ".tflint.hcl")
		runStarterOK(t, iac, env, tflintExtra, 0, "tflint", tflintCfg, "--init")
		runStarterOK(t, iac, env, nil, 0, "tflint", tflintCfg, "--recursive")
	}
	if hasTofu {
		runStarterOK(t, iac, env, nil, 0, "tofu", "test")
	}
}
