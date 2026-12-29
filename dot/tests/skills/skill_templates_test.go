package skills_test

import (
	"os"
	"path/filepath"
	"strings"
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
	runASTCheck(t, "skills/mlops/references/training/templates/pipeline.py", `
import ast, pathlib, sys
tree = ast.parse(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
all_names = [e.value for n in tree.body if isinstance(n, ast.Assign) for t in n.targets if isinstance(t, ast.Name) and t.id == "__all__" and isinstance(n.value, (ast.List, ast.Tuple)) for e in n.value.elts if isinstance(e, ast.Constant) and isinstance(e.value, str)]
assert all_names
`)
	runASTCheck(t, "skills/mlops/references/training/templates/settings.py", `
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

func TestInitLibraryAndInitCLIContracts(t *testing.T) {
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
}

func TestHTMLPageTemplateSourceContracts(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(testkit.RepoRoot(t), "skills/write/references/html/templates/page.py"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(data)
	lines := splitLines(src)
	if len(lines) == 0 || lines[0] != "#!/usr/bin/env -S uv run --quiet --no-project --script" {
		t.Fatalf("bad shebang: %q", lines)
	}
	if strings.Contains(src, "from __future__ import annotations") {
		t.Fatal("page.py must not use from __future__ import annotations")
	}
	for _, req := range []string{"dataclass(slots=True, frozen=True)", `\u003c`, "is_symlink", "argv: Sequence[str] | None = None", "tailwindcss-extra"} {
		if !strings.Contains(src, req) {
			t.Fatalf("page.py missing %q", req)
		}
	}
}

func TestHTMLPageTemplateRuntime(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	py := testkit.RequireNativeBinary(t, "python3")
	tmp := t.TempDir()
	stubs := filepath.Join(tmp, "stubs")
	writeFile(t, stubs, "altair.py", `
class _Obj:
    def __init__(self, *a, **kw): pass
    def encode(self, *a, **kw): return self
    def add_params(self, *a, **kw): return self
    def transform_filter(self, *a, **kw): return self
    def properties(self, *a, **kw): return self
    def to_dict(self): return {"note": "</script><script>alert(1)</script>"}
Chart = Data = MarkDef = Config = ViewConfig = AxisConfig = Y = YOffset = X = Scale = Color = Legend = Tooltip = binding_select = selection_point = _Obj
`)
	writeFile(t, stubs, "htpy.py", `
class Element:
    def __init__(self, tag="div", attrs=None, children=()):
        self.tag, self.attrs, self.children = tag, attrs or {}, children
    def __getitem__(self, item): return self
    def __str__(self): return "<div>ok</div>"
class _Tag:
    def __call__(self, *a, **kw): return Element()
    def __getitem__(self, item): return Element()
div = header = h1 = h2 = h3 = p = main = span = button = dialog = _Tag()
`)
	writeFile(t, stubs, "vl_convert.py", `
def javascript_bundle(snippet): return "/* <!-- keep */ " + snippet
`)
	binDir := filepath.Join(tmp, "bin")
	testkit.WriteExecutable(t, filepath.Join(binDir, "tailwindcss-extra"), "#!"+py+"\nimport sys; from pathlib import Path; Path(sys.argv[sys.argv.index('-o')+1]).write_text('body{color:#000}')\n", 0o755)
	pagePy := filepath.Join(root, "skills/write/references/html/templates/page.py")
	outHTML := filepath.Join(tmp, "out.html")
	env := testkit.BaseEnv(t, tmp,
		"PATH="+binDir+string(os.PathListSeparator)+filepath.Dir(py)+":/usr/bin:/bin",
		"PYTHONPATH="+stubs,
	)
	check := `
import importlib.util, json, pathlib, sys, tempfile
spec = importlib.util.spec_from_file_location("page_mod", sys.argv[1])
mod = importlib.util.module_from_spec(spec)
sys.modules["page_mod"] = mod
spec.loader.exec_module(mod)
out = pathlib.Path(sys.argv[2])
rc = mod.main(["-o", str(out), "--title", "<b>Title</b>", "--theme", "neutral"])
assert rc == 0, rc
html_text = out.read_text(encoding="utf-8")
assert r"\u003c/script>" in html_text, "JSON < not escaped"
assert "<!-- keep -->" not in html_text or "/* <!-- keep */" in html_text
assert "<\\!--" not in html_text
name, css, _, _ = mod._resolve_theme("neutral", r'@plugin "C:\tmp\1\theme.mjs"')
assert name == "neutral" and r'C:\tmp\1\theme.mjs' in css
with tempfile.TemporaryDirectory() as td:
    real = pathlib.Path(td) / "real"
    real.mkdir()
    link = pathlib.Path(td) / "link"
    link.symlink_to(real)
    try:
        mod._write_atomic(link / "x.html", "hi")
    except ValueError:
        pass
    else:
        raise AssertionError("expected symlink ancestor rejection")
`
	if res := testkit.Run(t, testkit.RunOpts{Dir: tmp, Env: env}, py, "-c", check, pagePy, outHTML); res.ExitCode != 0 {
		t.Fatalf("page.py runtime test failed:\n%s\n%s", res.Stdout, res.Stderr)
	}
}

func TestDotCLICommandInventoryParity(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	contracts, err := os.ReadFile(filepath.Join(root, "skills/dot-cli/references/contracts.md"))
	if err != nil {
		t.Fatal(err)
	}
	workflows, err := os.ReadFile(filepath.Join(root, "skills/dot-cli/references/daily-workflows.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		data string
	}{
		{"contracts.md", string(contracts)},
		{"daily-workflows.md", string(workflows)},
	} {
		for _, req := range []string{"github", "baseline", "covcheck", "gws", "mise", "upgrade"} {
			if !strings.Contains(tc.data, req) {
				t.Errorf("%s missing dot tool reference %q", tc.name, req)
			}
		}
	}
}
