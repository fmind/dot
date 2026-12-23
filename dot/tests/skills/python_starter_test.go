//go:build starter

package skills_test

import (
	"encoding/json/v2"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func materializePythonShared(tb testing.TB, project string, env []string, repl map[string]string, licenseTmpl string) {
	tb.Helper()
	runStarterOK(tb, project, env, nil, 0, "git", "init", "-q", "-b", "main")
	writeFile(tb, project, "src/starter_py/py.typed", "")
	writeFile(tb, project, "README.md", "# Starter Python\n")
	files := map[string]string{
		"LICENSE":                        "skills/github/references/project-license/templates/" + licenseTmpl,
		".gitattributes":                 "skills/python/references/foundation/templates/gitattributes",
		".gitignore":                     "skills/python/references/foundation/templates/gitignore",
		".ignore":                        "skills/python/references/foundation/templates/ignore",
		"AGENTS.md":                      "skills/python/references/foundation/templates/AGENTS.md.template",
		"mise.toml":                      "skills/python/references/foundation/templates/mise.toml",
		"lefthook.yml":                   "skills/python/references/foundation/templates/lefthook.yml",
		"dprint.jsonc":                   "skills/mise/templates/dprint.jsonc",
		".betterleaks.toml":              "skills/code-security/templates/betterleaks.toml",
		".github/workflows/ci.yml":       "skills/github/references/ci-cd/templates/ci.yml",
		".github/workflows/security.yml": "skills/github/references/ci-cd/templates/security.yml",
		".github/dependabot.yml":         "skills/github/templates/dependabot.yml",
		".github/arbitre.yaml":           "skills/github/templates/arbitre.yaml",
	}
	for dst, src := range files {
		writeFile(tb, project, dst, renderTemplate(tb, src, repl))
	}
}

func populatePythonProfile(tb testing.TB, project string, env []string, profile string, repl map[string]string) {
	tb.Helper()
	switch profile {
	case "library":
		writeFile(tb, project, "SECURITY.md", renderTemplate(tb, "skills/github/templates/SECURITY.md", repl))
		docsRepl := make(map[string]string, len(repl)+3)
		maps.Copy(docsRepl, repl)
		docsRepl["<audience>"] = "engineers"
		docsRepl["<achieve an outcome>"] = "ship verified packages"
		docsRepl["<expected output>"] = "0.1.0"
		zc := renderTemplate(tb, "skills/docs/references/site/templates/zensical.toml", docsRepl)
		for _, c := range []string{
			"# [project.plugins.mkdocstrings.handlers.python]",
			`# paths = ["src"]`,
			"# [project.plugins.api-autonav]",
			`# modules = ["src/starter_py"]`,
		} {
			zc = strings.ReplaceAll(zc, c, strings.TrimPrefix(c, "# "))
		}
		writeFile(tb, project, "zensical.toml", zc)
		writeFile(tb, project, "docs/index.md", renderTemplate(tb, "skills/docs/references/site/templates/index.md", docsRepl))
		runStarterOK(tb, project, env, nil, 0, "uv", "add", "--dev", "zensical>=0.1.7,<0.2", "mkdocstrings-python")
		writeFile(tb, project, "tests/test_library.py", renderTemplate(tb, "skills/python/references/foundation/templates/test_library.py.template", repl))
	case "cli":
		writeFile(tb, project, "src/starter_py/__init__.py", renderTemplate(tb, "skills/python/references/argparse/templates/init-cli.py", repl))
		writeFile(tb, project, "src/starter_py/__main__.py", renderTemplate(tb, "skills/python/references/argparse/templates/main.py.template", repl))
		writeFile(tb, project, "tests/test_smoke.py", renderTemplate(tb, "skills/python/references/argparse/templates/test_smoke.py.template", repl))
		writeFile(tb, project, "tests/test_cli.py", renderTemplate(tb, "skills/python/references/argparse/templates/test_cli.py.template", repl))
	case "web":
		runStarterOK(tb, project, env, nil, 0, "uv", "add", "fastapi>=0.165.2", "granian[uvloop]", "sqlalchemy[postgresql-asyncpg]", "pydantic", "pydantic-settings", "starlette>=1.10", "structlog", "opentelemetry-api")
		runStarterOK(tb, project, env, nil, 0, "uv", "add", "--dev", "granian[reload]", "httpx2>=2.18.1", "anyio", "testcontainers")
		writeFile(tb, project, "src/starter_py/__init__.py", renderTemplate(tb, "skills/python/references/fastapi/templates/init.py.template", repl))
		writeFile(tb, project, "src/starter_py/telemetry.py", renderTemplate(tb, "skills/python/references/foundation/templates/telemetry.py", repl))
		writeFile(tb, project, "src/starter_py/__main__.py", renderTemplate(tb, "skills/python/references/argparse/templates/main.py.template", repl))
		writeFile(tb, project, "tests/test_web.py", renderTemplate(tb, "skills/python/references/fastapi/templates/test_web.py.template", repl))
		writeFile(tb, project, "tests/test_integration.py", renderTemplate(tb, "skills/python/references/fastapi/templates/test_integration.py.template", repl))
		writeFile(tb, project, "tests/conftest.py", renderTemplate(tb, "skills/python/references/fastapi/templates/conftest.py", repl))
		writeFile(tb, project, ".env.example", renderTemplate(tb, "skills/python/references/fastapi/templates/env.example", repl))
		writeFile(tb, project, ".env", "DATABASE_URL=postgresql+asyncpg://env.invalid/db\nCORS_ORIGINS=[\"https://allowed.example\"]\n")
	case "mcp":
		runStarterOK(tb, project, env, nil, 0, "uv", "add", "mcp>=2")
		writeFile(tb, project, "src/starter_py/__init__.py", "\"\"\"Starter MCP package.\"\"\"\n\nfrom starter_py.server import __version__, main, server\n\n__all__ = [\"__version__\", \"main\", \"server\"]\n")
		writeFile(tb, project, "src/starter_py/__main__.py", renderTemplate(tb, "skills/python/references/argparse/templates/main.py.template", repl))
		writeFile(tb, project, "src/starter_py/server.py", renderTemplate(tb, "skills/agent-frameworks/references/mcp/templates/server.py", repl))
		writeFile(tb, project, "tests/test_protocol.py", renderTemplate(tb, "skills/agent-frameworks/references/mcp/templates/test_protocol.py.template", repl))
	default:
		runStarterOK(tb, project, env, nil, 0, "uv", "add", "polars", "pandera[polars]", "scikit-learn", "pydantic-settings[yaml]", "pydantic")
		writeFile(tb, project, "src/starter_py/settings.py", renderTemplate(tb, "skills/mlops/templates/settings.py", repl))
		writeFile(tb, project, "src/starter_py/pipeline.py", renderTemplate(tb, "skills/mlops/templates/pipeline.py", repl))
		writeFile(tb, project, "tests/test_pipeline.py", renderTemplate(tb, "skills/mlops/templates/test_pipeline.py.template", repl))
	}
}

func TestPythonStarterInstallCheckTestBuildAndEntrypoint(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	ver := pythonMajorMinor(t)
	for _, profile := range []string{"library", "cli", "web", "mcp", "ml"} {
		t.Run(profile, func(t *testing.T) {
			t.Parallel()
			testkit.AcquireHeavy(t)
			tmp := t.TempDir()
			project := filepath.Join(tmp, "starter")
			if err := os.MkdirAll(project, 0o755); err != nil {
				t.Fatal(err)
			}
			env := pythonStarterEnv(t, tmp)
			repl := map[string]string{
				"<owner>":              "example",
				"<slug>":               "starter-py",
				"<package>":            "starter_py",
				"<description>":        "Starter command line application",
				"<holder>":             "Fixture Author",
				"<year>":               "2026",
				"<python_major_minor>": ver,
			}
			manifest := renderTemplate(t, "skills/python/references/foundation/templates/pyproject.toml.template", repl)
			licenseTmpl := "PROPRIETARY"
			if profile == "library" {
				licenseTmpl = "MIT"
				manifest = strings.Replace(manifest, `license = "LicenseRef-Proprietary"`, `license = "MIT"`, 1)
				manifest = strings.Replace(manifest, `# Security = "https://`, `Security = "https://`, 1)
			}
			if profile == "cli" || profile == "web" || profile == "mcp" {
				manifest += "\n[project.scripts]\nstarter-py = \"starter_py:main\"\n"
			}
			if profile == "web" {
				manifest = strings.Replace(manifest, `filterwarnings = ["error"]`+"\n", "filterwarnings = [\"error\"]\nmarkers = [\n  \"integration: requires local Docker and disposable external services\",\n]\n", 1)
			}
			writeFile(t, project, "pyproject.toml", manifest)
			writeFile(t, project, ".python-version", ver+"\n")
			materializePythonShared(t, project, env, repl, licenseTmpl)
			if profile == "web" {
				misePath := filepath.Join(project, "mise.toml")
				data, _ := os.ReadFile(misePath)
				_ = os.WriteFile(misePath, []byte(strings.Replace(string(data), `run = "{{vars.uv}} pytest"`, `run = '{{vars.uv}} pytest -m "not integration"'`, 1)), 0o600)
			}
			writeFile(t, project, "src/starter_py/__init__.py", renderTemplate(t, "skills/python/references/foundation/templates/init-library.py", repl))
			populatePythonProfile(t, project, env, profile, repl)
			runStarterOK(t, project, env, nil, 0, "uv", "lock")
			runStarterOK(t, project, env, nil, 0, "uv", "sync", "--locked")
			runStarterOK(t, project, env, nil, 0, "dprint", "fmt")
			runStarterOK(t, project, env, nil, 0, "dprint", "check")
			runStarterOK(t, project, env, nil, 0, "lefthook", "validate")
			runStarterOK(t, project, env, nil, 0, "lychee", "--offline", "--include-fragments", "--no-progress", "--extensions", "md", ".")
			runStarterOK(t, project, env, nil, 0, "typos", "--config", filepath.Join(root, "skills/docs/references/site/templates/typos.toml"))
			runStarterOK(t, project, env, nil, 0, "arbitre", "--strict-exit")
			runStarterOK(t, project, env, nil, 0, "betterleaks", "fs", ".", "--config", ".betterleaks.toml", "--redact=100", "--no-banner")
			runStarterOK(t, project, env, nil, 0, "uv", "run", "--locked", "ruff", "format")
			runStarterOK(t, project, env, nil, 0, "uv", "run", "--locked", "ruff", "check")
			runStarterOK(t, project, env, nil, 0, "uv", "run", "--locked", "ruff", "format", "--check")
			runStarterOK(t, project, env, nil, 0, "uv", "run", "--locked", "ty", "check")
			runStarterOK(t, project, env, []string{"UV_NO_EDITABLE=1"}, 0, "uv", "sync", "--all-groups", "--locked")
			testCmd, testEnv := miseTaskCommand(t, project, "test")
			runStarterOK(t, project, env, append(testEnv, "UV_NO_EDITABLE=1"), 0, testCmd[0], testCmd[1:]...)
			runStarterOK(t, project, env, nil, 0, "uv", "build", "--clear", "--no-sources", "--out-dir", "dist")
			if profile == "library" {
				runStarterOK(t, project, env, nil, 0, "uv", "run", "--locked", "zensical", "build", "--clean", "--strict")
				if _, err := os.Stat(filepath.Join(project, "site/reference/starter_py/index.html")); err != nil {
					t.Fatalf("missing library API doc page: %v", err)
				}
			}
			verifyPythonWheel(t, project, env, profile)
		})
	}
}

func verifyPythonWheel(tb testing.TB, project string, env []string, profile string) {
	tb.Helper()
	runtime := filepath.Join(project, "runtime")
	runStarterOK(tb, project, env, nil, 0, "uv", "venv", runtime)
	wheels, err := filepath.Glob(filepath.Join(project, "dist", "*.whl"))
	if err != nil || len(wheels) == 0 {
		tb.Fatalf("no wheel found: %v", err)
	}
	reqs := runStarterOK(tb, project, env, nil, 0, "uv", "export", "--locked", "--no-dev", "--no-emit-project")
	var reqLines []string
	for _, line := range splitLines(reqs) {
		if line != "" && !strings.HasPrefix(line, "#") {
			reqLines = append(reqLines, line)
		}
	}
	if len(reqLines) > 0 {
		writeFile(tb, project, "runtime-requirements.txt", reqs)
		runStarterOK(tb, project, env, nil, 0, "uv", "pip", "sync", "--python", filepath.Join(runtime, "bin/python"), "--require-hashes", "runtime-requirements.txt")
	}
	runStarterOK(tb, project, env, nil, 0, "uv", "pip", "install", "--python", filepath.Join(runtime, "bin/python"), "--no-deps", wheels[0])
	outside := filepath.Join(project, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		tb.Fatal(err)
	}
	if got := runStarterOK(tb, outside, env, nil, 0, filepath.Join(runtime, "bin/python"), "-c", "import starter_py; print(starter_py.__version__)"); got != "0.1.0\n" {
		tb.Fatalf("wheel version = %q", got)
	}
	if profile == "cli" || profile == "web" || profile == "mcp" {
		for _, cmd := range [][]string{{filepath.Join(runtime, "bin/starter-py")}, {filepath.Join(runtime, "bin/python"), "-m", "starter_py"}} {
			if got := runStarterOK(tb, outside, env, nil, 0, cmd[0], append(cmd[1:], "--version")...); got != "0.1.0\n" {
				tb.Fatalf("%v --version = %q", cmd, got)
			}
			for _, flag := range []string{"-h", "--help"} {
				if got := runStarterOK(tb, outside, env, nil, 0, cmd[0], append(cmd[1:], flag)...); !strings.Contains(got, "starter-py") {
					tb.Fatalf("%v %s missing starter-py", cmd, flag)
				}
			}
			runStarterOK(tb, outside, env, nil, 2, cmd[0], append(cmd[1:], "--unknown-option")...)
			if profile == "cli" {
				if got := runStarterOK(tb, outside, env, nil, 0, cmd[0], append(cmd[1:], "greet", "--name", "Ada")...); got != "Hello, Ada!\n" {
					tb.Fatalf("greet = %q", got)
				}
				runStarterOK(tb, outside, env, nil, 2, cmd[0], cmd[1:]...)
			}
		}
		if profile == "cli" && len(reqLines) != 0 {
			tb.Fatalf("CLI profile must have zero runtime deps, got %v", reqLines)
		}
	}
}

func TestPEP723ScriptStarterLockAuditAndTypecheck(t *testing.T) {
	t.Parallel()
	testkit.AcquireHeavy(t)
	tmp := t.TempDir()
	env := pythonStarterEnv(t, tmp)
	script := filepath.Join(tmp, "script.py")
	copyFile(t, filepath.Join(testkit.RepoRoot(t), "skills/python/references/script/templates/script.py"), script)
	runStarterOK(t, tmp, env, nil, 0, "uv", "lock", "--script", script)
	if _, err := os.Stat(script + ".lock"); err != nil {
		t.Fatalf("missing script.py.lock: %v", err)
	}
	if got := runStarterOK(t, tmp, env, nil, 0, "uv", "run", "--locked", "--script", script, "--version"); got != "0.1.0\n" {
		t.Fatalf("--version = %q", got)
	}
	runStarterOK(t, tmp, env, nil, 0, "uv", "audit", "--preview-features", "audit-command", "--locked", "--script", script)
	scriptPy := strings.TrimSpace(runStarterOK(t, tmp, env, nil, 0, "uv", "python", "find", "--script", script))
	runStarterOK(t, tmp, env, nil, 0, testkit.RequireNativeBinary(t, "ty"), "check", "--python", scriptPy, script)
}

func TestPEP723ThirdPartyTemplatesPassTyScriptCheck(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	for _, rel := range []string{
		"skills/agent-harnesses/references/antigravity-sdk/templates/orchestrator.py",
		"skills/write/references/html/templates/page.py",
	} {
		t.Run(filepath.Base(rel), func(t *testing.T) {
			t.Parallel()
			testkit.AcquireHeavy(t)
			tmp := t.TempDir()
			script := filepath.Join(tmp, filepath.Base(rel))
			copyFile(t, filepath.Join(root, rel), script)
			runStarterOK(t, tmp, pythonStarterEnv(t, tmp), nil, 0, testkit.RequireNativeBinary(t, "ty"), "check", "--config", `project-manager.script="uv"`, script)
		})
	}
}

func TestPythonAcceptanceStarterValidates(t *testing.T) {
	t.Parallel()
	testkit.AcquireHeavy(t)
	tmp := t.TempDir()
	project := filepath.Join(tmp, "acceptance-starter")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	env := pythonStarterEnv(t, tmp)
	ver := pythonMajorMinor(t)
	repl := map[string]string{
		"<owner>":              "example",
		"<slug>":               "starter-py",
		"<package>":            "starter_py",
		"<description>":        "Starter acceptance application",
		"<holder>":             "Fixture Author",
		"<year>":               "2026",
		"<python_major_minor>": ver,
	}
	writeFile(t, project, "pyproject.toml", renderTemplate(t, "skills/python/references/foundation/templates/pyproject.toml.template", repl))
	writeFile(t, project, ".python-version", ver+"\n")
	materializePythonShared(t, project, env, repl, "PROPRIETARY")
	writeFile(t, project, "src/starter_py/__init__.py", renderTemplate(t, "skills/python/references/foundation/templates/init-library.py", repl)+"\n\ndef greet(name: str) -> str:\n    \"\"\"Return a greeting for one customer name.\"\"\"\n    return f\"Hello, {name}!\"\n")
	writeFile(t, project, "tests/claims/test_orders.py", "\"\"\"Customer Greetings\n\nPublic greeting contracts.\n\"\"\"\n\nimport pytest\nfrom pytest_claims import claim, masked, record, step\n\nfrom starter_py import greet\n\n\nclass TestPersonalizedGreeting:\n    \"\"\"Personalized Greeting\n\n    Deterministic greeting responses.\n    \"\"\"\n\n    @claim(id=\"GREET-NAMED\", tags=(\"api\",))\n    @pytest.mark.parametrize(\n        (\"customer\", \"expected\"),\n        [(\"Ada\", \"Hello, Ada!\"), (\"Grace\", \"Hello, Grace!\")],\n        ids=[\"ada\", \"grace\"],\n    )\n    def test_greet_customer(self, customer: str, expected: str) -> None:\n        \"\"\"Greets a named customer cleanly.\"\"\"\n        with step(\"Call `greet()` through the public API\"):\n            actual = greet(customer)\n            record(customer=customer, output=actual, session_token=masked(\"synth-tok-1234\"))\n            assert actual == expected\n")
	writeFile(t, project, "tests/test_unit.py", "from starter_py import greet\n\n\ndef test_greet_unit() -> None:\n    assert greet(\"Ada\") == \"Hello, Ada!\"\n")
	runStarterOK(t, project, env, nil, 0, "git", "config", "user.name", "Fixture Author")
	runStarterOK(t, project, env, nil, 0, "git", "config", "user.email", "fixture@example.invalid")
	runStarterOK(t, project, env, nil, 0, "git", "remote", "add", "origin", "https://github.com/example/starter-py.git")
	runStarterOK(t, project, env, nil, 0, "git", "add", ".")
	runStarterOK(t, project, env, nil, 0, "git", "commit", "-q", "-m", "initial")

	runStarterOK(t, project, env, nil, 0, "uv", "lock")
	runStarterOK(t, project, env, nil, 0, "uv", "sync", "--locked")
	runStarterOK(t, project, env, nil, 0, "uv", "run", "--locked", "ruff", "check")
	runStarterOK(t, project, env, nil, 0, "uv", "run", "--locked", "ruff", "format", "--check")
	runStarterOK(t, project, env, nil, 0, "uv", "run", "--locked", "ty", "check")
	if out := runStarterOK(t, project, env, nil, 0, "uv", "run", "--locked", "pytest", "-q", "-m", "not claims"); !strings.Contains(out, "1 passed") {
		t.Fatalf("unit tests unexpected: %s", out)
	}
	claimsCmd, claimsEnv := miseTaskCommand(t, project, "claims")
	claimsOut := runStarterOK(t, project, env, claimsEnv, 0, claimsCmd[0], claimsCmd[1:]...)
	if !strings.Contains(claimsOut, "2 passed") || !strings.Contains(claimsOut, "wrote 1 module(s)") {
		t.Fatalf("claims output unexpected: %s", claimsOut)
	}
	ordersMD, _ := os.ReadFile(filepath.Join(project, "claims/orders.md"))
	if !strings.Contains(string(ordersMD), "GREET-NAMED: Greets a named customer cleanly") || strings.Contains(string(ordersMD), "synth-tok-1234") {
		t.Fatalf("unexpected orders.md: %s", string(ordersMD))
	}
	ordersJSONBytes, _ := os.ReadFile(filepath.Join(project, "claims/json/orders.json"))
	var ordersJSON struct {
		SchemaVersion int `json:"schema_version"`
		Counts        struct {
			Implemented int `json:"implemented"`
		} `json:"counts"`
	}
	if err := json.Unmarshal(ordersJSONBytes, &ordersJSON); err != nil || ordersJSON.SchemaVersion != 1 || ordersJSON.Counts.Implemented != 1 {
		t.Fatalf("unexpected orders.json: %s", string(ordersJSONBytes))
	}
	testCmd, testEnv := miseTaskCommand(t, project, "test")
	if out := runStarterOK(t, project, env, testEnv, 0, testCmd[0], append(testCmd[1:], "--claims-check")...); !strings.Contains(out, "verified 1 module(s)") {
		t.Fatalf("claims check unexpected: %s", out)
	}
	badTest := writeFile(t, project, "tests/claims/test_bad_mock.py", "\"\"\"Bad Mock\"\"\"\n\nfrom pytest_claims import claim\n\n\n@claim(id=\"BAD-MOCK\")\ndef test_uses_monkeypatch(monkeypatch) -> None:\n    \"\"\"Must reject monkeypatch.\"\"\"\n    assert monkeypatch is not None\n")
	badRes := testkit.Run(t, testkit.RunOpts{Dir: project, Env: env}, "uv", "run", "--locked", "pytest", "-q", badTest)
	_ = os.Remove(badTest)
	if badRes.ExitCode != 4 || !strings.Contains(badRes.Stdout+badRes.Stderr, "uses forbidden fixture(s): monkeypatch") {
		t.Fatalf("expected forbidden fixture error: %+v", badRes)
	}
	runStarterOK(t, project, env, nil, 0, "dprint", "check")
	runStarterOK(t, project, env, nil, 0, "betterleaks", "fs", ".", "--config", ".betterleaks.toml", "--redact=100", "--no-banner")
}
