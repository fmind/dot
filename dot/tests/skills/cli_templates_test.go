package skills_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/testkit"
)

const (
	packagedDistName = "fmind-cli-fixture"
)

func setupDistInfo(tb testing.TB, dir string) {
	tb.Helper()
	writeFile(tb, dir, "fmind_cli_fixture-0.1.0.dist-info/METADATA", "Metadata-Version: 2.1\nName: "+packagedDistName+"\nVersion: 0.1.0\n")
}

func invokeCLITemplate(tb testing.TB, scriptPath string, extraEnv []string, args ...string) testkit.Result {
	tb.Helper()
	py := testkit.RequireNativeBinary(tb, "python3")
	env := testkit.EnvWithout(testkit.BaseEnv(tb, filepath.Dir(scriptPath), "NO_COLOR=1", "TERM=dumb"), "FORCE_COLOR", "PYTHON_COLORS")
	env = testkit.EnvWith(env, extraEnv...)
	fullArgs := append([]string{scriptPath}, args...)
	return testkit.Run(tb, testkit.RunOpts{Dir: filepath.Dir(scriptPath), Env: env, Timeout: 20 * time.Second}, py, fullArgs...)
}

func TestCLITemplateInformationWithoutInputs(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	initCLIBytes, err := os.ReadFile(filepath.Join(root, "skills/python/references/argparse/templates/init-cli.py"))
	if err != nil {
		t.Fatal(err)
	}
	scriptBytes, err := os.ReadFile(filepath.Join(root, "skills/python/references/script/templates/script.py"))
	if err != nil {
		t.Fatal(err)
	}

	for _, tmpl := range []string{"packaged", "script"} {
		for _, flag := range []string{"-h", "--help", "--version"} {
			t.Run(tmpl+"/"+flag, func(t *testing.T) {
				t.Parallel()
				tmp := t.TempDir()
				setupDistInfo(t, tmp)
				src := string(scriptBytes)
				if tmpl == "packaged" {
					src = string(initCLIBytes) + "\nif __name__ == \"__main__\":\n    main()\n"
				}
				src = strings.ReplaceAll(src, "<description>", "Fixture CLI")
				src = strings.ReplaceAll(src, "<slug>", packagedDistName)
				script := writeFile(t, tmp, "cli.py", src)
				res := invokeCLITemplate(t, script, []string{"PYTHONPATH=" + tmp}, flag)
				if res.ExitCode != 0 || strings.TrimSpace(res.Stdout) == "" || res.Stderr != "" || strings.Contains(res.Stdout, "\x1b[") {
					t.Fatalf("%s %s failed: %+v", tmpl, flag, res)
				}
			})
		}
	}
}

func TestPackagedTemplateNeedsNoThirdPartyImport(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	initCLIBytes, err := os.ReadFile(filepath.Join(root, "skills/python/references/argparse/templates/init-cli.py"))
	if err != nil {
		t.Fatal(err)
	}
	src := strings.ReplaceAll(string(initCLIBytes), "<slug>", packagedDistName)
	tmp := t.TempDir()
	setupDistInfo(t, tmp)
	py := testkit.RequireNativeBinary(t, "python3")
	checkStdlib := `import ast, sys
tree = ast.parse(sys.stdin.read())
imports = {n.names[0].name.split('.')[0] for n in ast.walk(tree) if isinstance(n, ast.Import)} | {
    n.module.split('.')[0] for n in ast.walk(tree) if isinstance(n, ast.ImportFrom) and n.level == 0 and n.module
}
extra = imports - (sys.stdlib_module_names | {'__future__'})
assert not extra, f'third-party imports: {extra}'
`
	if res := testkit.Run(t, testkit.RunOpts{Stdin: src}, py, "-I", "-c", checkStdlib); res.ExitCode != 0 {
		t.Fatalf("stdlib check failed: %s%s", res.Stdout, res.Stderr)
	}
	script := writeFile(t, tmp, "cli.py", src+"\nif __name__ == \"__main__\":\n    main()\n")
	extraEnv := []string{"PYTHONPATH=" + tmp}
	greeted := invokeCLITemplate(t, script, extraEnv, "greet", "--name", "Ada")
	if greeted.ExitCode != 0 || greeted.Stdout != "Hello, Ada!\n" || greeted.Stderr != "" {
		t.Fatalf("greet failed: %+v", greeted)
	}
	for _, args := range [][]string{{}, {"gret"}, {"greet", "--nam", "Ada"}} { // typos: ignore-line
		rej := invokeCLITemplate(t, script, extraEnv, args...)
		if rej.ExitCode != 2 || rej.Stdout != "" || !strings.HasPrefix(rej.Stderr, "usage:") {
			t.Fatalf("args %v expected exit 2 usage error, got %+v", args, rej)
		}
	}
	jsonRej := invokeCLITemplate(t, script, extraEnv, "greet", "--json", "--name", " ")
	if jsonRej.ExitCode != 2 || jsonRej.Stdout != "" || !strings.HasPrefix(jsonRej.Stderr, "usage:") {
		t.Fatalf("expected exit 2 usage error, got %+v", jsonRej)
	}
	forcedColor := invokeCLITemplate(t, script, extraEnv, "greet", "--color=always", "--name", "Ada")
	if forcedColor.ExitCode != 0 || !strings.Contains(forcedColor.Stdout, "\x1b[1mAda\x1b[0m") {
		t.Fatalf("expected --color=always ANSI output under NO_COLOR=1, got %+v", forcedColor)
	}
	lastWinsAlways := invokeCLITemplate(t, script, extraEnv, "--no-color", "greet", "--color=always", "--name", "Ada")
	if lastWinsAlways.ExitCode != 0 || !strings.Contains(lastWinsAlways.Stdout, "\x1b[1mAda\x1b[0m") {
		t.Fatalf("expected last flag --color=always to override --no-color, got %+v", lastWinsAlways)
	}
	lastWinsNever := invokeCLITemplate(t, script, extraEnv, "--color=always", "greet", "--no-color", "--name", "Ada")
	if lastWinsNever.ExitCode != 0 || lastWinsNever.Stdout != "Hello, Ada!\n" || lastWinsNever.Stderr != "" {
		t.Fatalf("expected last flag --no-color to override --color=always, got %+v", lastWinsNever)
	}
	badColor := invokeCLITemplate(t, script, extraEnv, "greet", "--json", "--color=bogus")
	if badColor.ExitCode != 2 || badColor.Stdout != "" || !strings.HasPrefix(badColor.Stderr, "usage:") {
		t.Fatalf("expected exit 2 usage error for --color=bogus, got %+v", badColor)
	}
}

func TestScriptTemplateDeclaresNoDependencies(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(testkit.RepoRoot(t), "skills/python/references/script/templates/script.py"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "# dependencies = []\n") {
		t.Fatal("script.py must declare # dependencies = []")
	}
}

func TestScriptPathsAreLiteral(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(testkit.RepoRoot(t), "skills/python/references/script/templates/script.py"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"report[red].txt", "report[/].txt", "report:smile:.txt"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			script := writeFile(t, tmp, "cli.py", string(data))
			writeFile(t, tmp, name, "")
			res := invokeCLITemplate(t, script, nil, name, "--verbose")
			if res.ExitCode != 0 || !strings.Contains(res.Stdout, name) || !strings.Contains(res.Stderr, name) || strings.Contains(res.Stdout+res.Stderr, "\x1b[") {
				t.Fatalf("literal path %q failed: %+v", name, res)
			}
		})
	}
}

func TestScriptErrorsDoNotDiscloseExceptionValues(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(testkit.RepoRoot(t), "skills/python/references/script/templates/script.py"))
	if err != nil {
		t.Fatal(err)
	}
	const placeholder = "# ... do the real work here ..."
	if strings.Count(string(data), placeholder) != 1 {
		t.Fatal("expected single placeholder in script.py")
	}
	for _, errType := range []string{"PermissionError", "RuntimeError"} {
		for _, verbose := range []bool{false, true} {
			name := errType
			if verbose {
				name += "-verbose"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				tmp := t.TempDir()
				src := strings.Replace(string(data), placeholder, `raise `+errType+`("SYNTHETIC_CREDENTIAL_MARKER")`, 1)
				script := writeFile(t, tmp, "cli.py", src)
				writeFile(t, tmp, "input.txt", "")
				args := []string{"input.txt"}
				if verbose {
					args = append(args, "--verbose")
				}
				res := invokeCLITemplate(t, script, nil, args...)
				if res.ExitCode != 1 || res.Stdout != "" || !strings.Contains(res.Stderr, "Error:") ||
					strings.Contains(res.Stderr, "SYNTHETIC_CREDENTIAL_MARKER") || strings.Contains(res.Stderr, "Traceback") {
					t.Fatalf("error boundary failed: %+v", res)
				}
			})
		}
	}
}

func TestScriptTemplateRejectsBlankOutputAndReportsOSErrorType(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(testkit.RepoRoot(t), "skills/python/references/script/templates/script.py"))
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	src := strings.Replace(string(data), "# ... do the real work here ...", `raise PermissionError("SECRET")`, 1)
	script := writeFile(t, tmp, "cli.py", src)
	writeFile(t, tmp, "input.txt", "")
	if blank := invokeCLITemplate(t, script, nil, "input.txt", "--output", "   "); blank.ExitCode != 2 {
		t.Fatalf("expected blank output exit 2, got %+v", blank)
	}
	errRes := invokeCLITemplate(t, script, nil, "input.txt")
	if errRes.ExitCode != 1 || !strings.Contains(errRes.Stderr, "PermissionError") || strings.Contains(errRes.Stderr, "SECRET") {
		t.Fatalf("unexpected OSError output: %+v", errRes)
	}
}
