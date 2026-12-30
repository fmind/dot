package skills_test

import (
	"bytes"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/testkit"
)

func renderTemplate(tb testing.TB, rel string, repl map[string]string) string {
	tb.Helper()
	data, err := os.ReadFile(filepath.Join(testkit.RepoRoot(tb), rel))
	if err != nil {
		tb.Fatalf("read template %s: %v", rel, err)
	}
	out := string(data)
	for old, val := range repl {
		out = strings.ReplaceAll(out, old, val)
	}
	return out
}

func extractGoDepVersions(tb testing.TB, dotDir string, mods []string) map[string]string {
	tb.Helper()
	data, err := os.ReadFile(filepath.Join(dotDir, "go.mod"))
	if err != nil {
		tb.Fatalf("read dot/go.mod: %v", err)
	}
	want := make(map[string]bool, len(mods))
	for _, m := range mods {
		want[m] = true
	}
	versions := make(map[string]string, len(mods))
	for line := range strings.SplitSeq(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && want[fields[0]] {
			versions[fields[0]] = fields[1]
		}
	}
	for _, m := range mods {
		if versions[m] == "" {
			tb.Fatalf("dot/go.mod missing version for %s", m)
		}
	}
	return versions
}

func extractGoSumLines(tb testing.TB, dotDir string, versions map[string]string) string {
	tb.Helper()
	data, err := os.ReadFile(filepath.Join(dotDir, "go.sum"))
	if err != nil {
		tb.Fatalf("read dot/go.sum: %v", err)
	}
	var b strings.Builder
	for line := range strings.SplitSeq(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		ver, ok := versions[fields[0]]
		if ok && (fields[1] == ver || fields[1] == ver+"/go.mod") {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	if b.Len() == 0 {
		tb.Fatalf("no matching go.sum lines for %v", versions)
	}
	return b.String()
}

const goCLIStarterProbeTest = `package main

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func cleanColorEnv(extra ...string) []string {
	skip := map[string]bool{
		"NO_COLOR":       true,
		"FORCE_COLOR":    true,
		"CLICOLOR_FORCE": true,
		"CLICOLOR":       true,
	}
	env := make([]string, 0, len(os.Environ())+len(extra))
	for _, entry := range os.Environ() {
		k, _, _ := strings.Cut(entry, "=")
		if !skip[k] {
			env = append(env, entry)
		}
	}
	return append(env, extra...)
}

func TestDevNullIsNotTTY(t *testing.T) {
	t.Parallel()

	f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("open %s: %v", os.DevNull, err)
	}
	t.Cleanup(func() { _ = f.Close() })
	if isTTY(f) {
		t.Fatalf("isTTY(%s) = true, want false", os.DevNull)
	}
}

func TestCLIBinary(t *testing.T) {
	t.Parallel()

	bin := filepath.Join(t.TempDir(), "starter-go")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, out)
	}

	ver, err := exec.CommandContext(t.Context(), bin, "--version").Output()
	if err != nil {
		t.Fatalf("--version failed: %v", err)
	}
	verToken, hasPrefix := strings.CutPrefix(strings.TrimSpace(string(ver)), "starter-go version ")
	if !hasPrefix || verToken == "" || strings.ContainsAny(verToken, " \t\r\n") {
		t.Fatalf("--version = %q, want starter-go version <ver>", ver)
	}

	greet := exec.CommandContext(t.Context(), bin, "greet")
	greet.Env = cleanColorEnv("GREET_NAME=Ada")
	if out, gerr := greet.Output(); gerr != nil || string(out) != "Hello, Ada!\n" {
		t.Fatalf("greet = (%q, %v), want Hello, Ada!", out, gerr)
	}

	forceColor := exec.CommandContext(t.Context(), bin, "greet")
	forceColor.Env = cleanColorEnv("GREET_NAME=Ada", "FORCE_COLOR=1")
	if out, ferr := forceColor.Output(); ferr != nil || string(out) != "\x1b[1mHello, Ada!\x1b[0m\n" {
		t.Fatalf("FORCE_COLOR=1 = (%q, %v), want bold ANSI", out, ferr)
	}

	for _, args := range [][]string{{"--no-color", "greet"}, {"greet", "--no-color"}, {"greet", "--color=never"}, {"greet", "--color=always", "--no-color"}} {
		cmd := exec.CommandContext(t.Context(), bin, args...)
		cmd.Env = cleanColorEnv("GREET_NAME=Ada", "FORCE_COLOR=1")
		if out, cerr := cmd.Output(); cerr != nil || string(out) != "Hello, Ada!\n" {
			t.Fatalf("%v = (%q, %v), want plain output", args, out, cerr)
		}
	}

	for _, env := range [][]string{{"GREET_NAME=Ada", "NO_COLOR=1", "FORCE_COLOR=1"}, {"GREET_NAME=Ada", "CLICOLOR=0"}} {
		cmd := exec.CommandContext(t.Context(), bin, "greet")
		cmd.Env = cleanColorEnv(env...)
		if out, cerr := cmd.Output(); cerr != nil || string(out) != "Hello, Ada!\n" {
			t.Fatalf("env %v = (%q, %v), want plain output", env, out, cerr)
		}
	}

	for _, args := range [][]string{{"--color=always", "greet"}, {"greet", "--color", "always"}} {
		cmd := exec.CommandContext(t.Context(), bin, args...)
		cmd.Env = cleanColorEnv("GREET_NAME=Ada", "NO_COLOR=1")
		if out, cerr := cmd.Output(); cerr != nil || string(out) != "\x1b[1mHello, Ada!\x1b[0m\n" {
			t.Fatalf("%v = (%q, %v), want bold ANSI", args, out, cerr)
		}
	}

	greetJSON := exec.CommandContext(t.Context(), bin, "greet", "--json")
	greetJSON.Env = cleanColorEnv("GREET_NAME=Ada")
	if out, jerr := greetJSON.Output(); jerr != nil || string(out) != "{\"message\":\"Hello, Ada!\"}\n" {
		t.Fatalf("greet --json = (%q, %v)", out, jerr)
	}

	helpOut, err := exec.CommandContext(t.Context(), bin, "greet", "--help").Output()
	if err != nil || strings.Contains(string(helpOut), "--version") {
		t.Fatalf("greet --help err=%v out=%q", err, helpOut)
	}

	for _, tc := range []struct {
		args     []string
		wantExit int
		wantCode string
		wantMsg  string
		wantHint bool
	}{
		{[]string{"greet", "--json", "unexpected-arg"}, 2, "usage_error", "", true},
		{[]string{"greet", "--json", "--unknown-flag"}, 2, "usage_error", "", true},
		{[]string{"greet", "--name", "", "--json"}, 1, "runtime_error", "greet: empty name", false},
	} {
		cmd := exec.CommandContext(t.Context(), bin, tc.args...)
		cmd.Env = cleanColorEnv()
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		runErr := cmd.Run()
		exitErr, ok := errors.AsType[*exec.ExitError](runErr)
		if !ok || exitErr.ExitCode() != tc.wantExit || stdout.Len() != 0 {
			t.Fatalf("%v = (stdout=%q stderr=%q err=%v), want exit %d", tc.args, stdout.String(), stderr.String(), runErr, tc.wantExit)
		}
		var env struct {
			ErrorCode string ` + "`json:\"error_code\"`" + `
			Message   string ` + "`json:\"message\"`" + `
			Hint      string ` + "`json:\"hint\"`" + `
		}
		if uerr := json.Unmarshal(stderr.Bytes(), &env); uerr != nil || env.ErrorCode != tc.wantCode || env.Message == "" {
			t.Fatalf("%v bad JSON error: %v %+v (%q)", tc.args, uerr, env, stderr.String())
		}
		if tc.wantMsg != "" && env.Message != tc.wantMsg {
			t.Fatalf("%v message = %q, want %q", tc.args, env.Message, tc.wantMsg)
		}
		if tc.wantHint && env.Hint == "" {
			t.Fatalf("%v expected hint: %+v", tc.args, env)
		}
	}

	for _, tc := range [][]string{
		{"-v"},
		{"--unknown-flag"},
		{"--version", "unexpected-arg"},
		{"unknown-subcommand"},
		{"greet", "--version"},
		{"greet", "--unknown-flag"},
		{"greet", "--color=bogus"},
		{"greet", "unexpected-arg"},
	} {
		runErr := exec.CommandContext(t.Context(), bin, tc...).Run()
		if exitErr, ok := errors.AsType[*exec.ExitError](runErr); !ok || exitErr.ExitCode() != 2 {
			t.Fatalf("%v err = %v, want exit 2", tc, runErr)
		}
	}

	if runtime.GOOS != "windows" {
		pipeCmd := exec.CommandContext(t.Context(), bin, "--help")
		pr, pw, perr := os.Pipe()
		if perr != nil {
			t.Fatal(perr)
		}
		_ = pr.Close()
		pipeCmd.Stdout = pw
		var pipeErr bytes.Buffer
		pipeCmd.Stderr = &pipeErr
		runErr := pipeCmd.Run()
		_ = pw.Close()
		if runErr != nil || pipeErr.Len() != 0 {
			t.Fatalf("EPIPE exit = %v (stderr=%q), want nil/empty", runErr, pipeErr.String())
		}
	}
}
`

const goOfflineHTTPServerProbeTest = `package starter_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/starter-go"
)

func TestOfflineHTTPHandler(t *testing.T) {
	t.Parallel()

	h := starter.NewHandler(slog.New(slog.DiscardHandler), "0.1.0")
	for _, tc := range []struct {
		path string
		code int
		ct   string
		want string
	}{
		{"/health", http.StatusOK, "application/json", ` + "`\"status\":\"ok\"`" + `},
		{"/v1/greetings/Ada", http.StatusOK, "application/json", ` + "`\"message\":\"Hello, Ada!\"`" + `},
		{"/v1/greetings/%20", http.StatusBadRequest, "application/problem+json", ` + "`\"status\":400`" + `},
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.code || rec.Header().Get("Content-Type") != tc.ct || !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("GET %s = %d %q %s", tc.path, rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Fatalf("GET %s X-Content-Type-Options = %q", tc.path, got)
		}
	}
}
`

func TestGoCLIStarterTemplatesCompileAndPassTestsOffline(t *testing.T) {
	t.Parallel()
	testkit.AcquireHeavy(t)
	root := testkit.RepoRoot(t)
	dotDir := filepath.Join(root, "dot")
	goBin := testkit.RequireNativeBinary(t, "go")
	project := t.TempDir()
	cacheDir := t.TempDir()

	repl := map[string]string{
		"<import_path>": "example.com/starter-go",
		"<package>":     "starter",
		"<slug>":        "starter-go",
		"<description>": "Fixture Go CLI",
	}
	mods := []string{
		"github.com/urfave/cli/v3",
		"golang.org/x/sys",
		"golang.org/x/term",
	}
	versions := extractGoDepVersions(t, dotDir, mods)

	var goMod strings.Builder
	goMod.WriteString("module example.com/starter-go\n\ngo 1.27\n\nrequire (\n")
	for _, m := range mods {
		goMod.WriteString("\t" + m + " " + versions[m] + "\n")
	}
	goMod.WriteString(")\n")

	mainGo := renderTemplate(t, "skills/go/templates/cli/main.go.template", repl)
	if !strings.Contains(mainGo, "signal.Notify") || strings.Contains(mainGo, "signal.Ignore") {
		t.Fatal("rendered Go CLI main.go must use signal.Notify and not signal.Ignore for SIGPIPE")
	}

	writeFile(t, project, "go.mod", goMod.String())
	writeFile(t, project, "go.sum", extractGoSumLines(t, dotDir, versions))
	writeFile(t, project, "starter.go", renderTemplate(t, "skills/go/templates/lib.go.template", repl))
	writeFile(t, project, "starter_test.go", renderTemplate(t, "skills/go/templates/lib_test.go.template", repl))
	writeFile(t, project, "server.go", renderTemplate(t, "skills/go/templates/http-api/server.go.template", repl))
	writeFile(t, project, "server_test.go", goOfflineHTTPServerProbeTest)
	writeFile(t, project, "cmd/starter-go/main.go", mainGo)
	writeFile(t, project, "cmd/starter-go/main_test.go", renderTemplate(t, "skills/go/templates/cli/main_test.go.template", repl))
	writeFile(t, project, "cmd/starter-go/probe_test.go", goCLIStarterProbeTest)
	writeFile(t, project, ".golangci.yml", renderTemplate(t, "skills/go/templates/golangci.yml", repl))

	env := testkit.EnvWith(
		testkit.BaseEnv(t, project, "PATH="+filepath.Dir(goBin)+":/usr/bin:/bin", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local"),
		goToolCacheEnv(t, cacheDir)...,
	)
	res := testkit.Run(t, testkit.RunOpts{Dir: project, Env: env, Timeout: 120 * time.Second}, goBin, "test", "-race", "-count=1", "./...")
	if res.ExitCode != 0 {
		t.Fatalf("offline Go starter tests failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	gci := testkit.RequireNativeBinary(t, "golangci-lint")
	lintEnv := testkit.PrependPath(env, filepath.Dir(gci))
	if lres := testkit.Run(t, testkit.RunOpts{Dir: project, Env: lintEnv, Timeout: 120 * time.Second}, gci, "run", "./..."); lres.ExitCode != 0 {
		t.Fatalf("golangci-lint failed on Go starter (%d):\n%s\n%s", lres.ExitCode, lres.Stdout, lres.Stderr)
	}
}

func TestAllGoTemplatesParseAndObeyInvariants(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	repl := map[string]string{
		"<import_path>": "example.com/starter",
		"<package>":     "starter",
		"<slug>":        "starter-app",
		"<description>": "Starter app",
		"<owner>":       "example",
		"<repo>":        "starter",
	}
	fset := token.NewFileSet()
	var checked int
	err := filepath.WalkDir(filepath.Join(root, "skills"), func(p string, d os.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go.template") {
			return nil
		}
		checked++
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		src := string(raw)
		for old, val := range repl {
			src = strings.ReplaceAll(src, old, val)
		}
		if _, perr := parser.ParseFile(fset, p, src, parser.ParseComments); perr != nil {
			t.Errorf("%s failed Go syntax parse: %v", p, perr)
		} else if formatted, ferr := format.Source([]byte(src)); ferr != nil {
			t.Errorf("%s failed go/format check: %v", p, ferr)
		} else if !bytes.Equal(formatted, []byte(src)) {
			t.Errorf("%s is not gofmt-formatted", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("expected at least one .go.template file")
	}
}

func TestPythonCLIAndLibraryStarterTemplatesValidateOffline(t *testing.T) {
	t.Parallel()
	pyBin := testkit.RequireNativeBinary(t, "python3")
	ruffBin := testkit.RequireNativeBinary(t, "ruff")
	tyBin := testkit.RequireNativeBinary(t, "ty")

	cliProj := t.TempDir()
	cliRepl := map[string]string{
		"<package>":            "starter_py",
		"<slug>":               "starter-py",
		"<description>":        "Fixture Python CLI",
		"<python_major_minor>": "3.15",
		"<holder>":             "Fixture",
		"<owner>":              "example",
	}
	writeFile(t, cliProj, "pyproject.toml", renderTemplate(t, "skills/python/templates/pyproject.toml.template", cliRepl))
	writeFile(t, cliProj, "src/starter_py/__init__.py", renderTemplate(t, "skills/python/templates/argparse/init-cli.py", cliRepl))
	writeFile(t, cliProj, "src/starter_py/__main__.py", "\"\"\"Module entry point.\"\"\"\n\nfrom starter_py import main\n\nif __name__ == \"__main__\":\n    main()\n")
	writeFile(t, cliProj, "src/starter_py-0.1.0.dist-info/METADATA", "Metadata-Version: 2.1\nName: starter-py\nVersion: 0.1.0\n")

	libProj := t.TempDir()
	libRepl := map[string]string{
		"<package>":            "starter_lib",
		"<slug>":               "starter-lib",
		"<description>":        "Fixture Python library",
		"<python_major_minor>": "3.15",
		"<holder>":             "Fixture",
		"<owner>":              "example",
	}
	writeFile(t, libProj, "pyproject.toml", renderTemplate(t, "skills/python/templates/pyproject.toml.template", libRepl))
	writeFile(t, libProj, "src/starter_lib/__init__.py", renderTemplate(t, "skills/python/templates/init-library.py", libRepl))
	writeFile(t, libProj, "src/starter_lib-0.1.0.dist-info/METADATA", "Metadata-Version: 2.1\nName: starter-lib\nVersion: 0.1.0\n")

	for _, proj := range []string{cliProj, libProj} {
		ruffEnv := testkit.BaseEnv(t, proj, "PATH="+filepath.Dir(ruffBin)+":/usr/bin:/bin")
		if res := testkit.Run(t, testkit.RunOpts{Dir: proj, Env: ruffEnv, Timeout: 20 * time.Second}, ruffBin, "check", "--no-cache", "src"); res.ExitCode != 0 {
			t.Fatalf("ruff check failed in %s:\n%s\n%s", proj, res.Stdout, res.Stderr)
		}
		if res := testkit.Run(t, testkit.RunOpts{Dir: proj, Env: ruffEnv, Timeout: 20 * time.Second}, ruffBin, "format", "--check", "--no-cache", "src"); res.ExitCode != 0 {
			t.Fatalf("ruff format --check failed in %s:\n%s\n%s", proj, res.Stdout, res.Stderr)
		}
		tyEnv := testkit.BaseEnv(t, proj, "PATH="+filepath.Dir(tyBin)+string(os.PathListSeparator)+filepath.Dir(pyBin)+":/usr/bin:/bin")
		if res := testkit.Run(t, testkit.RunOpts{Dir: proj, Env: tyEnv, Timeout: 20 * time.Second}, tyBin, "check", "--project", proj, "--python-version", "3.15", "src"); res.ExitCode != 0 {
			t.Fatalf("ty check failed in %s:\n%s\n%s", proj, res.Stdout, res.Stderr)
		}
	}

	const cliProbe = `
import io, json, subprocess, sys
import starter_py as pkg
assert pkg.__version__ == "0.1.0"
buf = io.StringIO()
pkg.write_json(buf, {"a": 1})
assert buf.getvalue() == '{"a":1}\n'
try:
    _ = pkg.__getattr__("missing")
except AttributeError:
    pass
else:
    raise AssertionError("expected AttributeError")
res = subprocess.run([sys.executable, "-m", "starter_py", "greet", "--name", "Ada", "--json"], capture_output=True, text=True, check=True)
assert json.loads(res.stdout) == {"greeting": "Hello, Ada!"}
`
	const libProbe = `
import logging
import starter_lib as lib
assert lib.__version__ == "0.1.0"
assert any(isinstance(h, logging.NullHandler) for h in logging.getLogger("starter_lib").handlers)
try:
    _ = lib.__getattr__("missing")
except AttributeError:
    pass
else:
    raise AssertionError("expected AttributeError")
`
	for _, tc := range []struct {
		name  string
		dir   string
		probe string
	}{
		{"cli", cliProj, cliProbe},
		{"library", libProj, libProbe},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			env := testkit.BaseEnv(t, tc.dir,
				"PATH="+filepath.Dir(pyBin)+":/usr/bin:/bin",
				"PYTHONPATH="+filepath.Join(tc.dir, "src"),
				"PYTHONDONTWRITEBYTECODE=1",
			)
			if res := testkit.Run(t, testkit.RunOpts{Dir: tc.dir, Env: env, Timeout: 30 * time.Second}, pyBin, "-c", tc.probe); res.ExitCode != 0 {
				t.Fatalf("python probe failed for %s:\n%s\n%s", tc.name, res.Stdout, res.Stderr)
			}
		})
	}
}

func TestAllPythonTemplatesParseAndPassRuff(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	pyBin := testkit.RequireNativeBinary(t, "python3")
	ruffBin := testkit.RequireNativeBinary(t, "ruff")
	repl := map[string]string{
		"<package>":            "starter_py",
		"<slug>":               "starter-py",
		"<description>":        "Fixture Python app",
		"<python_major_minor>": "3.15",
		"<holder>":             "Fixture",
		"<owner>":              "example",
	}
	stage := t.TempDir()
	writeFile(t, stage, "pyproject.toml", renderTemplate(t, "skills/python/templates/pyproject.toml.template", repl)+"\n[tool.ruff.lint.isort]\nknown-first-party = [\"starter_py\"]\n")
	writeFile(t, stage, "src/starter_py/__init__.py", "\"\"\"Fixture package.\"\"\"\n")
	var checked int
	var hasTests bool
	var pyFiles []string
	err := filepath.WalkDir(filepath.Join(root, "skills"), func(p string, d os.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() || !strings.HasSuffix(p, ".py.template") {
			return nil
		}
		checked++
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		src := string(raw)
		for old, val := range repl {
			src = strings.ReplaceAll(src, old, val)
		}
		rel, _ := filepath.Rel(root, p)
		flat := strings.ReplaceAll(strings.ReplaceAll(filepath.ToSlash(rel), "/", "__"), ".py.template", ".py")
		subDir := "src/starter_py"
		if strings.HasPrefix(filepath.Base(p), "test_") {
			subDir = "tests"
			hasTests = true
		}
		pyFiles = append(pyFiles, writeFile(t, stage, filepath.Join(subDir, flat), src))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(pyFiles) > 0 {
		pyArgs := append([]string{"-I", "-c", "import ast, pathlib, sys\nfor p in sys.argv[1:]:\n    ast.parse(pathlib.Path(p).read_text(encoding='utf-8'), filename=p)"}, pyFiles...)
		if pres := testkit.Run(t, testkit.RunOpts{Env: testkit.BaseEnv(t, stage)}, pyBin, pyArgs...); pres.ExitCode != 0 {
			t.Fatalf("Python AST parse failed on Python templates:\n%s%s", pres.Stdout, pres.Stderr)
		}
	}
	if checked == 0 {
		t.Fatal("expected at least one Python template file")
	}
	ruffTargets := []string{"src"}
	if hasTests {
		ruffTargets = append(ruffTargets, "tests")
	}
	ruffEnv := testkit.BaseEnv(t, stage, "PATH="+filepath.Dir(ruffBin)+":/usr/bin:/bin")
	checkArgs := append([]string{"check", "--no-cache", "--config", filepath.Join(stage, "pyproject.toml")}, ruffTargets...)
	if res := testkit.Run(t, testkit.RunOpts{Dir: stage, Env: ruffEnv, Timeout: 30 * time.Second}, ruffBin, checkArgs...); res.ExitCode != 0 {
		t.Fatalf("ruff check failed on Python templates:\n%s\n%s", res.Stdout, res.Stderr)
	}
	fmtArgs := append([]string{"format", "--check", "--no-cache", "--config", filepath.Join(stage, "pyproject.toml")}, ruffTargets...)
	if res := testkit.Run(t, testkit.RunOpts{Dir: stage, Env: ruffEnv, Timeout: 30 * time.Second}, ruffBin, fmtArgs...); res.ExitCode != 0 {
		t.Fatalf("ruff format --check failed on Python templates:\n%s\n%s", res.Stdout, res.Stderr)
	}
}
