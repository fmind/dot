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

func TestInitLibraryAndInitCLIContracts(t *testing.T) {
	t.Parallel()
	runASTCheck(t, "skills/python/templates/init-library.py", `
import ast, pathlib, sys
tree = ast.parse(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
assert any(isinstance(n, ast.Call) and isinstance(n.func, (ast.Attribute, ast.Name)) and (n.func.attr if isinstance(n.func, ast.Attribute) else n.func.id) == "NullHandler" for n in ast.walk(tree))
assert any(isinstance(n, ast.FunctionDef) and n.name == "__getattr__" for n in tree.body)
`)
	runASTCheck(t, "skills/python/templates/argparse/init-cli.py", `
import ast, pathlib, sys
tree = ast.parse(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
all_names = [e.value for n in tree.body if isinstance(n, ast.Assign) for t in n.targets if isinstance(t, ast.Name) and t.id == "__all__" and isinstance(n.value, (ast.List, ast.Tuple)) for e in n.value.elts if isinstance(e, ast.Constant) and isinstance(e.value, str)]
assert "__version__" in all_names
assert any((isinstance(n, ast.Attribute) and n.attr == "suppress") or (isinstance(n, ast.Name) and n.id == "suppress") for n in ast.walk(tree))
`)
}
