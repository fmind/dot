//go:build online

package skills_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/repocheck"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestOnlineWorkflowAudit(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	arbitreBin := testkit.RequireNativeBinary(t, "arbitre")

	wfPaths := testkit.WorkflowPaths(t)
	workflows := make([]string, 0, len(wfPaths))
	for _, abs := range wfPaths {
		rel, err := filepath.Rel(root, abs)
		if err != nil {
			t.Fatal(err)
		}
		slash := filepath.ToSlash(rel)
		if strings.HasPrefix(slash, ".github/workflows/") {
			workflows = append(workflows, slash)
		}
	}
	if len(workflows) == 0 {
		t.Fatal("expected at least one repo workflow target")
	}
	slices.Sort(workflows)

	env := testkit.RealHomeEnv(t)

	targets := slices.Clone(workflows)
	if _, err := os.Stat(filepath.Join(root, ".github", "dependabot.yml")); err == nil {
		targets = append(targets, ".github/dependabot.yml")
	}
	slices.Sort(targets)

	args := append([]string{"--online=strict", "--"}, targets...)
	res := testkit.Run(t, testkit.RunOpts{
		Dir:     root,
		Env:     env,
		Timeout: 180 * time.Second,
	}, arbitreBin, args...)
	if res.ExitCode != 0 {
		t.Fatalf("arbitre --online=strict failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}

func TestOnlineOpenTofuTemplates(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tofuBin := testkit.RequireNativeBinary(t, "tofu")

	canonicalDir := filepath.Join(root, "skills", "infra", "templates", "opentofu")
	versionsFile := filepath.Join(canonicalDir, "versions.tf")
	if _, err := os.Stat(versionsFile); err != nil {
		t.Fatalf("missing canonical OpenTofu file %s: %v", versionsFile, err)
	}

	dirSet := make(map[string]struct{})
	err := filepath.WalkDir(filepath.Join(root, "skills"), func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return walkErr
		}
		relDir, rerr := filepath.Rel(root, filepath.Dir(path))
		if rerr != nil {
			return rerr
		}
		relSlash := filepath.ToSlash(relDir)
		if !slices.Contains(strings.Split(relSlash, "/"), "templates") {
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".tf") && !strings.HasSuffix(name, ".tftest.hcl") {
			return nil
		}
		dirSet[relSlash] = struct{}{}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	templateDirs := make([]string, 0, len(dirSet))
	for dir := range dirSet {
		templateDirs = append(templateDirs, dir)
	}
	slices.Sort(templateDirs)
	if len(templateDirs) == 0 {
		t.Fatal("expected at least one OpenTofu template directory under skills/")
	}

	tmp := t.TempDir()
	realEnv := testkit.EnvMap(testkit.RealHomeEnv(t))
	delete(realEnv, "GH_TOKEN")
	delete(realEnv, "GITHUB_TOKEN")
	cacheDir := realEnv["TF_PLUGIN_CACHE_DIR"]
	if cacheDir == "" {
		homeCache := filepath.Join(realEnv["HOME"], ".terraform.d", "plugin-cache")
		if info, statErr := os.Stat(homeCache); statErr == nil && info.IsDir() {
			cacheDir = homeCache
		}
	}
	if cacheDir == "" {
		cacheDir = filepath.Join(tmp, "plugin-cache")
		if err := os.MkdirAll(cacheDir, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	realEnv["HOME"] = filepath.Join(tmp, "home")
	if err := os.MkdirAll(realEnv["HOME"], 0o750); err != nil {
		t.Fatal(err)
	}
	realEnv["TF_PLUGIN_CACHE_DIR"] = cacheDir
	realEnv["TF_IN_AUTOMATION"] = "1"
	tofuEnv := testkit.MapToEnv(realEnv)

	for _, rel := range templateDirs {
		srcDir := filepath.Join(root, filepath.FromSlash(rel))
		stage := filepath.Join(tmp, filepath.FromSlash(rel))

		entries, rerr := os.ReadDir(srcDir)
		if rerr != nil {
			t.Fatal(rerr)
		}
		var hasTF, hasVersions, hasTests bool
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			srcPath := filepath.Join(srcDir, name)
			switch {
			case strings.HasSuffix(name, ".tftest.hcl"):
				testkit.CopyFile(t, srcPath, filepath.Join(stage, "tests", name))
				hasTests = true
			case name == "versions.tf" || name == "providers.tf":
				testkit.CopyFile(t, srcPath, filepath.Join(stage, name))
				hasTF = true
				hasVersions = true
			case strings.HasSuffix(name, ".tf"):
				testkit.CopyFile(t, srcPath, filepath.Join(stage, name))
				hasTF = true
			}
		}
		if !hasTF {
			t.Fatalf("%s: no *.tf files found", rel)
		}
		if !hasVersions {
			testkit.CopyFile(t, versionsFile, filepath.Join(stage, "versions.tf"))
		}

		initRes := testkit.Run(t, testkit.RunOpts{Env: tofuEnv, Timeout: 180 * time.Second},
			tofuBin, "-chdir="+stage, "init", "-backend=false", "-input=false", "-no-color")
		if initRes.ExitCode != 0 {
			t.Fatalf("tofu init %s failed (%d):\n%s\n%s", rel, initRes.ExitCode, initRes.Stdout, initRes.Stderr)
		}
		valRes := testkit.Run(t, testkit.RunOpts{Env: tofuEnv, Timeout: 60 * time.Second},
			tofuBin, "-chdir="+stage, "validate", "-no-color")
		if valRes.ExitCode != 0 {
			t.Fatalf("tofu validate %s failed (%d):\n%s\n%s", rel, valRes.ExitCode, valRes.Stdout, valRes.Stderr)
		}
		if hasTests {
			testRes := testkit.Run(t, testkit.RunOpts{Env: tofuEnv, Timeout: 120 * time.Second},
				tofuBin, "-chdir="+stage, "test", "-no-color")
			if testRes.ExitCode != 0 {
				t.Fatalf("tofu test %s failed (%d):\n%s\n%s", rel, testRes.ExitCode, testRes.Stdout, testRes.Stderr)
			}
		}
	}
}

func runOnlinePythonStarterGate(t *testing.T, uvBin, dir string, env, pytestArgs []string) {
	t.Helper()
	steps := [][]string{
		{"sync", "--all-groups"},
		{"run", "--locked", "ruff", "check"},
		{"run", "--locked", "ruff", "format", "--check"},
		{"run", "--locked", "ty", "check"},
		append([]string{"run", "--locked", "pytest"}, pytestArgs...),
		{"build", "--clear", "--no-sources"},
		{"audit", "--locked"},
	}
	for _, args := range steps {
		res := testkit.Run(t, testkit.RunOpts{Dir: dir, Env: env, Timeout: 180 * time.Second}, uvBin, args...)
		if res.ExitCode != 0 {
			t.Fatalf("uv %s failed (%d):\n%s\n%s", strings.Join(args, " "), res.ExitCode, res.Stdout, res.Stderr)
		}
	}
}

func TestOnlinePythonStarters(t *testing.T) {
	t.Parallel()
	testkit.AcquireHeavy(t)
	root := testkit.RepoRoot(t)
	uvBin := testkit.RequireNativeBinary(t, "uv")
	pyBin := testkit.RequireNativeBinary(t, "python3")

	pins, err := repocheck.LoadCanonicalPins(root)
	if err != nil {
		t.Fatal(err)
	}
	pyVersion := pins.Tools["python"]
	pyMinor := pins.CanonicalPythonMinor
	if pyVersion == "" || pyMinor == "" {
		t.Fatalf("incomplete canonical Python pins: %+v", pins)
	}

	realHome := testkit.EnvMap(testkit.RealHomeEnv(t))
	isoHome := t.TempDir()
	uvCache := realHome["UV_CACHE_DIR"]
	if uvCache == "" {
		uvCache = filepath.Join(realHome["HOME"], ".cache", "uv")
	}
	uvPyInstall := realHome["UV_PYTHON_INSTALL_DIR"]
	if uvPyInstall == "" {
		uvPyInstall = filepath.Join(realHome["HOME"], ".local", "share", "uv", "python")
	}
	baseEnv := testkit.EnvWithout(testkit.RealHomeEnv(t), "UV_PROJECT", "VIRTUAL_ENV", "UV_LOCKED", "GH_TOKEN", "GITHUB_TOKEN")
	baseEnv = testkit.PrependPath(baseEnv, filepath.Dir(pyBin))
	baseEnv = testkit.PrependPath(baseEnv, filepath.Dir(uvBin))
	baseEnv = testkit.EnvWith(baseEnv,
		"HOME="+isoHome,
		"UV_CACHE_DIR="+uvCache,
		"UV_PYTHON_INSTALL_DIR="+uvPyInstall,
		"UV_MALWARE_CHECK=1",
		"PYTHONDONTWRITEBYTECODE=1",
		"TZ=UTC",
	)

	t.Run("fastapi", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		repl := map[string]string{
			"<slug>":               "starter-api",
			"<package>":            "starter_api",
			"<description>":        "Online FastAPI starter probe",
			"<python_major_minor>": pyMinor,
			"<holder>":             "Fixture",
			"<owner>":              "example",
		}
		pyproject := renderTemplate(t, "skills/python/templates/pyproject.toml.template", repl)
		pyproject = strings.Replace(pyproject, "dependencies = []", `dependencies = [
  "fastapi",
  "granian[uvloop]",
  "pydantic",
  "pydantic-settings",
  "sqlalchemy[postgresql-asyncpg]",
  "starlette",
  "structlog",
]

[project.scripts]
starter-api = "starter_api:main"`, 1)
		pyproject = strings.Replace(pyproject, "dev = [", `dev = [
  "anyio",
  "granian[reload]",
  "httpx2",`, 1)

		writeFile(t, dir, "pyproject.toml", pyproject)
		writeFile(t, dir, ".python-version", pyVersion+"\n")
		writeFile(t, dir, "README.md", "# starter-api\n")
		writeFile(t, dir, "LICENSE", "MIT\n")
		writeFile(t, dir, "src/starter_api/py.typed", "")
		writeFile(t, dir, "src/starter_api/__init__.py", renderTemplate(t, "skills/python/templates/fastapi/init.py.template", repl))
		writeFile(t, dir, "src/starter_api/__main__.py", "\"\"\"Module entry point.\"\"\"\n\nfrom starter_api import main\n\nif __name__ == \"__main__\":\n    main()\n")
		writeFile(t, dir, "src/starter_api/db.py", renderTemplate(t, "skills/python/templates/fastapi/db.py.template", repl))
		writeFile(t, dir, "tests/test_web.py", `import json

import pytest
from fastapi.testclient import TestClient

from starter_api import Settings, __version__, create_app, create_default_app


def test_app_headers_errors_and_logging(capsys: pytest.CaptureFixture[str]) -> None:
    assert __version__ == "0.1.0"
    app = create_default_app()
    assert app.max_body_size == 1_048_576
    with TestClient(app) as client:
        res = client.get("/health", headers={"Origin": "https://untrusted.example"})
    assert res.status_code == 200
    assert res.json() == {"status": "healthy"}
    assert "access-control-allow-origin" not in res.headers
    assert res.headers["strict-transport-security"].startswith("max-age=")

    test_app = create_app(Settings(environment="test"))

    @test_app.get("/boom")
    async def boom() -> dict[str, str]:
        raise RuntimeError("SYNTHETIC_SECRET")

    with TestClient(test_app, raise_server_exceptions=False) as client:
        err = client.get("/boom")
    assert err.status_code == 500
    assert err.headers["content-type"].startswith("application/problem+json")
    assert err.headers["x-content-type-options"] == "nosniff"
    assert "SYNTHETIC_SECRET" not in err.text
    out = capsys.readouterr().out
    assert "SYNTHETIC_SECRET" not in out
    records = [json.loads(line) for line in out.strip().splitlines() if line.startswith("{")]
    assert any(r.get("error_type") == "RuntimeError" for r in records)
`)

		runOnlinePythonStarterGate(t, uvBin, dir, baseEnv, nil)

		const dbProbe = `
import socket
from contextlib import asynccontextmanager
from fastapi import FastAPI, Request
from fastapi.testclient import TestClient
from pydantic import SecretStr
from starter_api.db import mount_database

events: list[str] = []

@asynccontextmanager
async def user_lifespan(_app: FastAPI):
    events.append("enter")
    yield {"custom": "ok"}
    events.append("exit")

app = FastAPI(lifespan=user_lifespan)

@app.get("/state")
async def get_state(request: Request) -> dict[str, str]:
    return {"custom": str(request.state.custom)}

with socket.socket() as sock:
    sock.bind(("127.0.0.1", 0))
    port = sock.getsockname()[1]

mount_database(app, SecretStr(f"postgresql+asyncpg://u:SECRET_PW@127.0.0.1:{port}/db"))
with TestClient(app) as client:
    assert client.get("/state").json() == {"custom": "ok"}
    res = client.get("/ready")
    assert res.status_code == 503 and "SECRET_PW" not in res.text
assert events == ["enter", "exit"]
`
		if probe := testkit.Run(t, testkit.RunOpts{Dir: dir, Env: baseEnv, Timeout: 60 * time.Second}, uvBin, "run", "--locked", "python", "-c", dbProbe); probe.ExitCode != 0 {
			t.Fatalf("fastapi db lifespan probe failed (%d):\n%s\n%s", probe.ExitCode, probe.Stdout, probe.Stderr)
		}
	})
}

func runOnlineGoStarterGate(t *testing.T, goBin, gciBin, dir string, baseEnv []string) {
	t.Helper()
	tidyEnv := testkit.EnvWith(baseEnv, "CGO_ENABLED=0")
	tidy := testkit.Run(t, testkit.RunOpts{Dir: dir, Env: tidyEnv, Timeout: 180 * time.Second}, goBin, "mod", "tidy")
	if tidy.ExitCode != 0 {
		t.Fatalf("go mod tidy failed (%d):\n%s\n%s", tidy.ExitCode, tidy.Stdout, tidy.Stderr)
	}
	testEnv := testkit.EnvWithout(baseEnv, "CGO_ENABLED")
	testRes := testkit.Run(t, testkit.RunOpts{Dir: dir, Env: testEnv, Timeout: 180 * time.Second}, goBin, "test", "-race", "-count=1", "./...")
	if testRes.ExitCode != 0 {
		t.Fatalf("go test -race failed (%d):\n%s\n%s", testRes.ExitCode, testRes.Stdout, testRes.Stderr)
	}
	buildRes := testkit.Run(t, testkit.RunOpts{Dir: dir, Env: tidyEnv, Timeout: 180 * time.Second}, goBin, "build", "./...")
	if buildRes.ExitCode != 0 {
		t.Fatalf("go build failed (%d):\n%s\n%s", buildRes.ExitCode, buildRes.Stdout, buildRes.Stderr)
	}
	lintRes := testkit.Run(t, testkit.RunOpts{Dir: dir, Env: tidyEnv, Timeout: 180 * time.Second}, gciBin, "run", "./...")
	if lintRes.ExitCode != 0 {
		t.Fatalf("golangci-lint run failed (%d):\n%s\n%s", lintRes.ExitCode, lintRes.Stdout, lintRes.Stderr)
	}
}

const (
	goHTTPAPIProbeTest = `package starter_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/starter"
)

func TestHandlerHealthGreetProblemAndHeaders(t *testing.T) {
	t.Parallel()

	h := starter.NewHandler(slog.New(slog.DiscardHandler), "0.1.0")
	for _, tc := range []struct {
		path string
		code int
		want string
	}{
		{"/health", http.StatusOK, ` + "`\"status\":\"ok\"`" + `},
		{"/v1/greetings/Ada", http.StatusOK, ` + "`\"message\":\"Hello, Ada!\"`" + `},
		{"/v1/greetings/%20", http.StatusBadRequest, ` + "`\"status\":400`" + `},
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.code || !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("GET %s = %d %s", tc.path, rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Fatalf("GET %s X-Content-Type-Options = %q", tc.path, got)
		}
	}
}
`

	goHTTPMainProbeTest = `package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestServerMainVersionAndShortFlagFree(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	if code := run([]string{"starter", "--version"}, &stdout, &stderr); code != 0 || !strings.HasPrefix(stdout.String(), "starter version ") {
		t.Fatalf("--version = (code=%d stdout=%q stderr=%q)", code, stdout.String(), stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"starter", "-v"}, &stdout, &stderr); code != 2 {
		t.Fatalf("-v = (code=%d stdout=%q stderr=%q), want exit 2", code, stdout.String(), stderr.String())
	}
}
`

	goWebUIProbeTest = `package starter_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"example.com/starter"
)

func TestUIHandlerRoutesHeadersAndCSRF(t *testing.T) {
	t.Parallel()

	h := starter.NewHandler(slog.New(slog.DiscardHandler), "0.1.0")

	health := httptest.NewRecorder()
	h.ServeHTTP(health, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health", nil))
	if health.Code != http.StatusOK || !strings.Contains(health.Body.String(), ` + "`\"status\":\"ok\"`" + `) {
		t.Fatalf("GET /health = %d %s", health.Code, health.Body.String())
	}

	page := httptest.NewRecorder()
	h.ServeHTTP(page, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Hello, Ada!") {
		t.Fatalf("GET / = %d %s", page.Code, page.Body.String())
	}

	partial := httptest.NewRecorder()
	h.ServeHTTP(partial, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/partials/greeting", nil))
	if partial.Code != http.StatusOK || !strings.Contains(partial.Body.String(), "Updated by Go.") {
		t.Fatalf("GET /partials/greeting = %d %s", partial.Code, partial.Body.String())
	}

	versionedHref := regexp.MustCompile(` + "`/static/app\\.css\\?v=[0-9a-f]+`" + `).FindString(page.Body.String())
	if versionedHref == "" {
		t.Fatalf("missing versioned CSS href in %s", page.Body.String())
	}
	css := httptest.NewRecorder()
	h.ServeHTTP(css, httptest.NewRequestWithContext(t.Context(), http.MethodGet, versionedHref, nil))
	if css.Code != http.StatusOK || !strings.Contains(css.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("GET %s = %d cache=%q", versionedHref, css.Code, css.Header().Get("Cache-Control"))
	}
	unversioned := httptest.NewRecorder()
	h.ServeHTTP(unversioned, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/static/app.css", nil))
	if unversioned.Code != http.StatusOK || strings.Contains(unversioned.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("unversioned CSS = %d cache=%q", unversioned.Code, unversioned.Header().Get("Cache-Control"))
	}

	csrfReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
	csrfReq.Header.Set("Sec-Fetch-Site", "cross-site")
	csrfRec := httptest.NewRecorder()
	h.ServeHTTP(csrfRec, csrfReq)
	if csrfRec.Code != http.StatusForbidden {
		t.Fatalf("cross-site POST / = %d, want 403", csrfRec.Code)
	}

	page2 := httptest.NewRecorder()
	h.ServeHTTP(page2, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	csp1, csp2 := page.Header().Get("Content-Security-Policy"), page2.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp1, "'nonce-") || !strings.Contains(csp1, "'strict-dynamic'") || csp1 == csp2 {
		t.Fatalf("unexpected nonce CSP headers: %q vs %q", csp1, csp2)
	}
	if page.Header().Get("Cross-Origin-Opener-Policy") != "same-origin" || page.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" {
		t.Fatalf("missing COOP/CORP headers: %v", page.Header())
	}
}
`

	goWorkerProbeTest = `package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestWorkerOnceAndVersion(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	if code := run([]string{"--version"}, &stdout, &stderr); code != 0 || !strings.HasPrefix(stdout.String(), "starter version ") {
		t.Fatalf("--version = (code=%d stdout=%q stderr=%q)", code, stdout.String(), stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"--once", "--concurrency", "2"}, &stdout, &stderr); code != 0 || !strings.Contains(stderr.String(), "processed item") {
		t.Fatalf("--once = (code=%d stdout=%q stderr=%q)", code, stdout.String(), stderr.String())
	}
}
`
)

func TestOnlineGoStarters(t *testing.T) {
	t.Parallel()
	testkit.AcquireHeavy(t)
	goBin := testkit.RequireNativeBinary(t, "go")
	gciBin := testkit.RequireNativeBinary(t, "golangci-lint")
	root := testkit.RepoRoot(t)

	pins, err := repocheck.LoadCanonicalPins(root)
	if err != nil {
		t.Fatal(err)
	}
	goMod := "module example.com/starter\n\ngo " + pins.CanonicalGoMinor + "\n"

	repl := map[string]string{
		"<import_path>": "example.com/starter",
		"<package>":     "starter",
		"<slug>":        "starter",
		"<description>": "Online starter probe",
	}
	gciBytes, err := os.ReadFile(filepath.Join(root, "skills/go/templates/golangci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	stylesBytes, err := os.ReadFile(filepath.Join(root, "skills/go/templates/web-ui/styles.css"))
	if err != nil {
		t.Fatal(err)
	}

	baseEnv := testkit.EnvWithout(testkit.RealHomeEnv(t), "GOFLAGS", "GOWORK", "GH_TOKEN", "GITHUB_TOKEN")
	baseEnv = testkit.PrependPath(baseEnv, filepath.Dir(gciBin))
	baseEnv = testkit.PrependPath(baseEnv, filepath.Dir(goBin))
	baseEnv = testkit.EnvWith(baseEnv, goToolCacheEnv(t, t.TempDir())...)
	baseEnv = testkit.EnvWith(baseEnv, "HOME="+t.TempDir(), "GOTOOLCHAIN=local", "TZ=UTC")

	stageCommon := func(t *testing.T, dir string, withLib bool) {
		t.Helper()
		writeFile(t, dir, "go.mod", goMod)
		writeFile(t, dir, ".golangci.yml", string(gciBytes))
		if withLib {
			writeFile(t, dir, "starter.go", renderTemplate(t, "skills/go/templates/lib.go.template", repl))
			writeFile(t, dir, "starter_test.go", renderTemplate(t, "skills/go/templates/lib_test.go.template", repl))
		}
	}

	cases := []struct {
		name    string
		withLib bool
		files   map[string]string
		inline  map[string]string
		preStep func(t *testing.T, dir string)
	}{
		{
			name:    "http-api",
			withLib: true,
			files: map[string]string{
				"server.go":           "skills/go/templates/http-api/server.go.template",
				"cmd/starter/main.go": "skills/go/templates/http-api/main.go.template",
			},
			inline: map[string]string{
				"server_test.go":           goHTTPAPIProbeTest,
				"cmd/starter/main_test.go": goHTTPMainProbeTest,
			},
		},
		{
			name:    "web-ui",
			withLib: true,
			files: map[string]string{
				"server.go":              "skills/go/templates/web-ui/server.go.template",
				"cmd/starter/main.go":    "skills/go/templates/http-api/main.go.template",
				"templates/layout.templ": "skills/go/templates/web-ui/layout.templ.template",
				"templates/home.templ":   "skills/go/templates/web-ui/home.templ.template",
			},
			inline: map[string]string{
				"server_test.go": goWebUIProbeTest,
			},
			preStep: func(t *testing.T, dir string) {
				t.Helper()
				writeFile(t, dir, "static/app.css", string(stylesBytes))
				writeFile(t, dir, "static/vendor/htmx.min.js", "/* htmx fixture */\n")
				templMod := filepath.Join(root, "dot", "tools", "templ.mod")
				gen := testkit.Run(t, testkit.RunOpts{Dir: dir, Env: testkit.EnvWith(baseEnv, "CGO_ENABLED=0"), Timeout: 180 * time.Second}, goBin, "tool", "-modfile="+templMod, "templ", "generate")
				if gen.ExitCode != 0 {
					t.Fatalf("templ generate failed (%d):\n%s\n%s", gen.ExitCode, gen.Stdout, gen.Stderr)
				}
			},
		},
		{
			name:    "worker",
			withLib: true,
			files: map[string]string{
				"cmd/starter/main.go": "skills/go/templates/worker/main.go.template",
			},
			inline: map[string]string{
				"cmd/starter/main_test.go": goWorkerProbeTest,
			},
		},
		{
			name: "mcp",
			files: map[string]string{
				"main.go":      "skills/agent-frameworks/templates/mcp/server.go.template",
				"main_test.go": "skills/agent-frameworks/templates/mcp/test_protocol.go.template",
			},
		},
		{
			name: "adk",
			files: map[string]string{
				"main.go":      "skills/agent-frameworks/templates/adk_go_main.go.template",
				"main_test.go": "skills/agent-frameworks/templates/adk_go_test.go.template",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			stageCommon(t, dir, tc.withLib)
			for dst, src := range tc.files {
				writeFile(t, dir, dst, renderTemplate(t, src, repl))
			}
			for dst, body := range tc.inline {
				writeFile(t, dir, dst, body)
			}
			if tc.preStep != nil {
				tc.preStep(t, dir)
			}
			runOnlineGoStarterGate(t, goBin, gciBin, dir, baseEnv)
		})
	}
}
