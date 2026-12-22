package skills_test

import (
	"path/filepath"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func runASTCheck(tb testing.TB, relPath, pyCheck string) {
	tb.Helper()
	full := filepath.Join(testkit.RepoRoot(tb), relPath)
	py := testkit.RequireNativeBinary(tb, "python3")
	res := testkit.Run(tb, testkit.RunOpts{Env: testkit.BaseEnv(tb, tb.TempDir())}, py, "-I", "-c", pyCheck, full)
	if res.ExitCode != 0 {
		tb.Fatalf("AST check failed for %s:\n%s%s", relPath, res.Stdout, res.Stderr)
	}
}

func TestOrchestratorTemplateContracts(t *testing.T) {
	t.Parallel()
	runASTCheck(t, "skills/agent-harnesses/references/antigravity-sdk/templates/orchestrator.py", `
import ast, pathlib, sys
tree = ast.parse(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
classes = {n.name for n in ast.walk(tree) if isinstance(n, ast.ClassDef)}
funcs = {n.name: n for n in ast.walk(tree) if isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef))}
names = {n.id for n in ast.walk(tree) if isinstance(n, ast.Name)}
assert "OrchestratorError" in classes
assert "READ_TOOLS" in names
assert {"BrokenPipeError", "KeyboardInterrupt"} <= names
cli_fn = funcs["cli"]
assert len(cli_fn.args.args) == 1 and cli_fn.args.args[0].arg == "argv"
assert cli_fn.returns is not None and ast.unparse(cli_fn.returns) == "int"
`)
}

func TestTelemetryTemplateContracts(t *testing.T) {
	t.Parallel()
	runASTCheck(t, "skills/python/references/foundation/templates/telemetry.py", `
import ast, pathlib, sys
tree = ast.parse(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
funcs = {n.name: n for n in ast.walk(tree) if isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef))}
assert "_safe_json_default" in funcs
all_names = [e.value for n in tree.body if isinstance(n, ast.Assign) for t in n.targets if isinstance(t, ast.Name) and t.id == "__all__" and isinstance(n.value, (ast.List, ast.Tuple)) for e in n.value.elts if isinstance(e, ast.Constant) and isinstance(e.value, str)]
assert all_names
calls = [n for n in ast.walk(tree) if isinstance(n, ast.Call) and isinstance(n.func, (ast.Name, ast.Attribute)) and (n.func.id if isinstance(n.func, ast.Name) else n.func.attr) == "JSONRenderer"]
assert any(kw.arg == "default" and isinstance(kw.value, ast.Name) and kw.value.id == "_safe_json_default" for c in calls for kw in c.keywords)
`)
}

func TestMLOpsTemplatesContracts(t *testing.T) {
	t.Parallel()
	runASTCheck(t, "skills/mlops/templates/pipeline.py", `
import ast, pathlib, sys
tree = ast.parse(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
all_names = [e.value for n in tree.body if isinstance(n, ast.Assign) for t in n.targets if isinstance(t, ast.Name) and t.id == "__all__" and isinstance(n.value, (ast.List, ast.Tuple)) for e in n.value.elts if isinstance(e, ast.Constant) and isinstance(e.value, str)]
assert all_names
`)
	runASTCheck(t, "skills/mlops/templates/settings.py", `
import ast, pathlib, sys
tree = ast.parse(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
all_names = [e.value for n in tree.body if isinstance(n, ast.Assign) for t in n.targets if isinstance(t, ast.Name) and t.id == "__all__" and isinstance(n.value, (ast.List, ast.Tuple)) for e in n.value.elts if isinstance(e, ast.Constant) and isinstance(e.value, str)]
assert all_names
calls = [n for n in ast.walk(tree) if isinstance(n, ast.Call) and isinstance(n.func, ast.Name) and n.func.id == "SettingsConfigDict"]
assert calls
kw = {k.arg: ast.unparse(k.value) for k in calls[0].keywords if k.arg}
assert kw.get("extra") == "'forbid'" and kw.get("frozen") == "True" and kw.get("str_strip_whitespace") == "True"
`)
}

func TestInitLibraryAndInitCLIAndMCPServerContracts(t *testing.T) {
	t.Parallel()
	runASTCheck(t, "skills/python/references/foundation/templates/init-library.py", `
import ast, pathlib, sys
tree = ast.parse(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
assert any(isinstance(n, ast.Call) and isinstance(n.func, (ast.Attribute, ast.Name)) and (n.func.attr if isinstance(n.func, ast.Attribute) else n.func.id) == "NullHandler" for n in ast.walk(tree))
assert any(isinstance(n, ast.FunctionDef) and n.name == "__getattr__" for n in tree.body)
`)
	runASTCheck(t, "skills/python/references/argparse/templates/init-cli.py", `
import ast, pathlib, sys
tree = ast.parse(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
all_names = [e.value for n in tree.body if isinstance(n, ast.Assign) for t in n.targets if isinstance(t, ast.Name) and t.id == "__all__" and isinstance(n.value, (ast.List, ast.Tuple)) for e in n.value.elts if isinstance(e, ast.Constant) and isinstance(e.value, str)]
assert all_names
assert any((isinstance(n, ast.Attribute) and n.attr == "suppress") or (isinstance(n, ast.Name) and n.id == "suppress") for n in ast.walk(tree))
`)
	runASTCheck(t, "skills/agent-frameworks/references/mcp/templates/server.py", `
import ast, pathlib, sys
tree = ast.parse(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
all_names = [e.value for n in tree.body if isinstance(n, ast.Assign) for t in n.targets if isinstance(t, ast.Name) and t.id == "__all__" and isinstance(n.value, (ast.List, ast.Tuple)) for e in n.value.elts if isinstance(e, ast.Constant) and isinstance(e.value, str)]
assert all_names
names = {n.id for n in ast.walk(tree) if isinstance(n, ast.Name)}
assert {"KeyboardInterrupt", "OSError"} <= names
calls = [n for n in ast.walk(tree) if isinstance(n, ast.Call) and isinstance(n.func, ast.Attribute) and n.func.attr == "error"]
assert any(c.args and isinstance(c.args[0], ast.Constant) and "--host" in str(c.args[0].value) for c in calls)
`)
}
