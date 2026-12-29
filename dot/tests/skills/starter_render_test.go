package skills_test

import (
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
	mods := []string{"github.com/google/go-cmp", "github.com/urfave/cli/v3"}
	versions := extractGoDepVersions(t, dotDir, mods)

	var goMod strings.Builder
	goMod.WriteString(renderTemplate(t, "skills/go/references/foundation/templates/go.mod.template", repl))
	goMod.WriteString("\nrequire (\n")
	for _, m := range mods {
		goMod.WriteString("\t" + m + " " + versions[m] + "\n")
	}
	goMod.WriteString(")\n")

	mainGo := renderTemplate(t, "skills/go/references/cli/templates/main.go.template", repl)
	if !strings.Contains(mainGo, "signal.Notify") || strings.Contains(mainGo, "signal.Ignore") {
		t.Fatal("rendered Go CLI main.go must use signal.Notify and not signal.Ignore for SIGPIPE")
	}

	writeFile(t, project, "go.mod", goMod.String())
	writeFile(t, project, "go.sum", extractGoSumLines(t, dotDir, versions))
	writeFile(t, project, "starter.go", renderTemplate(t, "skills/go/references/foundation/templates/lib.go.template", repl))
	writeFile(t, project, "starter_test.go", renderTemplate(t, "skills/go/references/foundation/templates/lib_test.go.template", repl))
	writeFile(t, project, "cmd/starter-go/main.go", mainGo)
	writeFile(t, project, "cmd/starter-go/main_test.go", renderTemplate(t, "skills/go/references/cli/templates/main_test.go.template", repl))
	writeFile(t, project, ".golangci.yml", renderTemplate(t, "skills/go/references/foundation/templates/golangci.yml", repl))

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
		if strings.Contains(src, "signal.Ignore") {
			t.Errorf("%s uses signal.Ignore (use signal.Notify)", p)
		}
		if strings.Contains(src, "slog.SetDefault") {
			t.Errorf("%s calls slog.SetDefault", p)
		}
		if _, perr := parser.ParseFile(fset, p, src, parser.ParseComments); perr != nil {
			t.Errorf("%s failed Go syntax parse: %v", p, perr)
		} else if _, ferr := format.Source([]byte(src)); ferr != nil {
			t.Errorf("%s failed go/format check: %v", p, ferr)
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

func TestPythonCLIAndLibraryStarterTemplatesPassTestsOffline(t *testing.T) {
	t.Parallel()
	pyBin := testkit.RequireNativeBinary(t, "python3")
	pytestBin := testkit.RequireNativeBinary(t, "pytest")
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
	writeFile(t, cliProj, "pyproject.toml", renderTemplate(t, "skills/python/references/foundation/templates/pyproject.toml.template", cliRepl))
	writeFile(t, cliProj, "src/starter_py/__init__.py", renderTemplate(t, "skills/python/references/argparse/templates/init-cli.py", cliRepl))
	writeFile(t, cliProj, "src/starter_py/__main__.py", renderTemplate(t, "skills/python/references/argparse/templates/main.py.template", cliRepl))
	writeFile(t, cliProj, "src/starter_py-0.1.0.dist-info/METADATA", "Metadata-Version: 2.1\nName: starter-py\nVersion: 0.1.0\n")
	writeFile(t, cliProj, "tests/test_cli.py", renderTemplate(t, "skills/python/references/argparse/templates/test_cli.py.template", cliRepl))
	writeFile(t, cliProj, "tests/test_smoke.py", renderTemplate(t, "skills/python/references/argparse/templates/test_smoke.py.template", cliRepl))

	libProj := t.TempDir()
	libRepl := map[string]string{
		"<package>":            "starter_lib",
		"<slug>":               "starter-lib",
		"<description>":        "Fixture Python library",
		"<python_major_minor>": "3.15",
		"<holder>":             "Fixture",
		"<owner>":              "example",
	}
	writeFile(t, libProj, "pyproject.toml", renderTemplate(t, "skills/python/references/foundation/templates/pyproject.toml.template", libRepl))
	writeFile(t, libProj, "src/starter_lib/__init__.py", renderTemplate(t, "skills/python/references/foundation/templates/init-library.py", libRepl))
	writeFile(t, libProj, "src/starter_lib-0.1.0.dist-info/METADATA", "Metadata-Version: 2.1\nName: starter-lib\nVersion: 0.1.0\n")
	writeFile(t, libProj, "tests/test_library.py", renderTemplate(t, "skills/python/references/foundation/templates/test_library.py.template", libRepl))

	for _, proj := range []string{cliProj, libProj} {
		ruffEnv := testkit.BaseEnv(t, proj, "PATH="+filepath.Dir(ruffBin)+":/usr/bin:/bin")
		if res := testkit.Run(t, testkit.RunOpts{Dir: proj, Env: ruffEnv, Timeout: 20 * time.Second}, ruffBin, "check", "--no-cache", "src", "tests"); res.ExitCode != 0 {
			t.Fatalf("ruff check failed in %s:\n%s\n%s", proj, res.Stdout, res.Stderr)
		}
		if res := testkit.Run(t, testkit.RunOpts{Dir: proj, Env: ruffEnv, Timeout: 20 * time.Second}, ruffBin, "format", "--check", "--no-cache", "src", "tests"); res.ExitCode != 0 {
			t.Fatalf("ruff format --check failed in %s:\n%s\n%s", proj, res.Stdout, res.Stderr)
		}
		tyEnv := testkit.BaseEnv(t, proj, "PATH="+filepath.Dir(tyBin)+string(os.PathListSeparator)+filepath.Dir(pyBin)+":/usr/bin:/bin")
		if res := testkit.Run(t, testkit.RunOpts{Dir: proj, Env: tyEnv, Timeout: 20 * time.Second}, tyBin, "check", "--project", proj, "--python-version", "3.15", "src"); res.ExitCode != 0 {
			t.Fatalf("ty check failed in %s:\n%s\n%s", proj, res.Stdout, res.Stderr)
		}
	}

	pytestPath := strings.Join([]string{filepath.Dir(pytestBin), filepath.Dir(pyBin), "/usr/bin:/bin"}, string(os.PathListSeparator))
	for _, tc := range []struct {
		name  string
		dir   string
		tests []string
	}{
		{"cli", cliProj, []string{"tests/test_cli.py", "tests/test_smoke.py"}},
		{"library", libProj, []string{"tests/test_library.py"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			env := testkit.BaseEnv(t, tc.dir,
				"PATH="+pytestPath,
				"PYTHONPATH="+filepath.Join(tc.dir, "src"),
				"PYTHONDONTWRITEBYTECODE=1",
			)
			pytestIni := writeFile(t, tc.dir, "pytest-offline.ini", "[pytest]\n")
			args := append([]string{"-q", "-c", pytestIni, "--rootdir", tc.dir}, tc.tests...)
			if res := testkit.Run(t, testkit.RunOpts{Dir: tc.dir, Env: env, Timeout: 30 * time.Second}, pytestBin, args...); res.ExitCode != 0 {
				t.Fatalf("pytest failed for %s:\n%s\n%s", tc.name, res.Stdout, res.Stderr)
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
	writeFile(t, stage, "pyproject.toml", renderTemplate(t, "skills/python/references/foundation/templates/pyproject.toml.template", repl)+"\n[tool.ruff.lint.isort]\nknown-first-party = [\"starter_py\"]\n")
	writeFile(t, stage, "src/starter_py/__init__.py", "\"\"\"Fixture package.\"\"\"\n")
	var checked int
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
			t.Fatalf("Python AST parse failed on .py.template files:\n%s%s", pres.Stdout, pres.Stderr)
		}
	}
	if checked == 0 {
		t.Fatal("expected at least one .py.template file")
	}
	ruffEnv := testkit.BaseEnv(t, stage, "PATH="+filepath.Dir(ruffBin)+":/usr/bin:/bin")
	if res := testkit.Run(t, testkit.RunOpts{Dir: stage, Env: ruffEnv, Timeout: 30 * time.Second}, ruffBin, "check", "--no-cache", "--config", filepath.Join(stage, "pyproject.toml"), "--ignore=D100", "src", "tests"); res.ExitCode != 0 {
		t.Fatalf("ruff check failed on .py.template files:\n%s\n%s", res.Stdout, res.Stderr)
	}
	if res := testkit.Run(t, testkit.RunOpts{Dir: stage, Env: ruffEnv, Timeout: 30 * time.Second}, ruffBin, "format", "--check", "--no-cache", "--config", filepath.Join(stage, "pyproject.toml"), "src", "tests"); res.ExitCode != 0 {
		t.Fatalf("ruff format --check failed on .py.template files:\n%s\n%s", res.Stdout, res.Stderr)
	}
}

func TestGoWebUIAndObservabilityTemplatesContracts(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	read := func(rel string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(data)
	}

	server := read("skills/go/references/web-ui/templates/server.go.template")
	for _, want := range []string{
		"templ.WithNonce",
		"crypto/rand",
		"'strict-dynamic'",
		"Cross-Origin-Opener-Policy",
		"Cross-Origin-Resource-Policy",
	} {
		if !strings.Contains(server, want) {
			t.Errorf("web-ui server.go.template missing %q", want)
		}
	}

	layout := read("skills/go/references/web-ui/templates/layout.templ.template")
	if !strings.Contains(layout, "nonce={ templ.GetNonce(ctx) }") {
		t.Errorf("web-ui layout.templ.template missing nonce={ templ.GetNonce(ctx) }")
	}

	serverTest := read("skills/go/references/web-ui/templates/server_test.go.template")
	for _, want := range []string{
		"'nonce-",
		"'strict-dynamic'",
		"Cross-Origin-Opener-Policy",
		"Cross-Origin-Resource-Policy",
	} {
		if !strings.Contains(serverTest, want) {
			t.Errorf("web-ui server_test.go.template missing %q", want)
		}
	}

	httpMain := read("skills/go/references/http-api/templates/main.go.template")
	if !strings.Contains(httpMain, "slog.LevelWarn") || !strings.Contains(httpMain, `"WARNING"`) {
		t.Errorf("http-api main.go.template must map slog.LevelWarn to WARNING for Cloud Logging")
	}

	telemetry := read("skills/go/references/foundation/templates/telemetry.go.template")
	for _, want := range []string{
		"NewCloudTraceHandler",
		`"trace_id"`,
		`"span_id"`,
		`"logging.googleapis.com/trace"`,
		`"logging.googleapis.com/spanId"`,
		`"logging.googleapis.com/trace_sampled"`,
	} {
		if !strings.Contains(telemetry, want) {
			t.Errorf("foundation telemetry.go.template missing %q", want)
		}
	}
}
