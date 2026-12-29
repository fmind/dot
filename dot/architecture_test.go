package dot_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const modulePrefix = "github.com/fmind/dot/dot/"

func classifyPkg(rel string) (layer int, ok bool) {
	switch rel {
	case "internal/buildinfo", "internal/errs", "internal/fsx", "internal/jsonc", "internal/yamlx":
		return 0, true
	case "internal/clix", "internal/policy", "internal/report":
		return 10, true
	case "internal/config", "internal/runner", "internal/secret":
		return 20, true
	case "internal/app":
		return 30, true
	case "internal/auth",
		"internal/configsync",
		"internal/contextbudget",
		"internal/misecheck",
		"internal/privacy",
		"internal/repo",
		"internal/skillcheck",
		"internal/tool/covcheck",
		"internal/tool/github",
		"internal/tool/gws",
		"internal/tool/mise":
		return 40, true
	case "internal/tool/gws/maildraft":
		return 45, true
	case "internal/diffcheck", "internal/repocheck", "internal/review", "internal/trust":
		return 50, true
	case "internal/doctor":
		return 60, true
	case "cmd/dot":
		return 70, true
	default:
		return 0, false
	}
}

func walkProdGo(t *testing.T, roots []string, skipTestkit bool, mode parser.Mode, fn func(relPath, relDir string, file *ast.File)) {
	t.Helper()
	fset := token.NewFileSet()
	for _, root := range roots {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			slash := filepath.ToSlash(p)
			if d.IsDir() {
				if skipTestkit && slash == "internal/testkit" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
				return nil
			}
			file, parseErr := parser.ParseFile(fset, p, nil, mode)
			if parseErr != nil {
				return parseErr
			}
			fn(slash, filepath.ToSlash(filepath.Dir(p)), file)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func checkToolImport(relPath, srcDir, dstRel string, dstLayer int) string {
	if !strings.HasPrefix(srcDir, "internal/tool/") {
		return ""
	}
	if dstRel == "internal/config" {
		return relPath + ": standalone tool package must not import internal/config"
	}
	if dstLayer >= 40 && !strings.HasPrefix(srcDir, dstRel+"/") {
		return relPath + ": standalone tool package " + srcDir + " must not import " + dstRel
	}
	return ""
}

func TestPackageImportDAG(t *testing.T) {
	t.Parallel()
	var violations []string
	walkProdGo(t, []string{"cmd", "internal"}, true, parser.ImportsOnly, func(relPath, relDir string, file *ast.File) {
		srcLayer, ok := classifyPkg(relDir)
		if !ok {
			violations = append(violations, relPath+": unclassified package "+relDir)
			return
		}
		for _, imp := range file.Imports {
			raw, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				violations = append(violations, relPath+": bad import "+imp.Path.Value)
				continue
			}
			dstRel, internal := strings.CutPrefix(raw, modulePrefix)
			if !internal {
				continue
			}
			if dstRel == "internal/testkit" || strings.HasPrefix(dstRel, "internal/testkit/") {
				violations = append(violations, relPath+": production package must not import "+dstRel)
				continue
			}
			dstLayer, ok := classifyPkg(dstRel)
			if !ok {
				violations = append(violations, relPath+": unclassified internal import "+dstRel)
				continue
			}
			if dstLayer > srcLayer || (dstLayer == srcLayer && dstRel != relDir) {
				violations = append(violations, relPath+": forbidden layer edge "+relDir+" -> "+dstRel)
				continue
			}
			if msg := checkToolImport(relPath, relDir, dstRel, dstLayer); msg != "" {
				violations = append(violations, msg)
			}
		}
	})

	// Keep internal/testkit on low-level seams (layers <= 20) so tests across all packages can import it cycle-free.
	walkProdGo(t, []string{"internal/testkit"}, false, parser.ImportsOnly, func(relPath, _ string, file *ast.File) {
		for _, imp := range file.Imports {
			raw, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				violations = append(violations, relPath+": bad import "+imp.Path.Value)
				continue
			}
			dstRel, internal := strings.CutPrefix(raw, modulePrefix)
			if !internal {
				continue
			}
			dstLayer, ok := classifyPkg(dstRel)
			if !ok || dstLayer > 20 {
				violations = append(violations, relPath+": internal/testkit may only import layers <= 20, got "+dstRel)
			}
		}
	})

	if len(violations) > 0 {
		t.Fatalf("architecture DAG violations:\n%s", strings.Join(violations, "\n"))
	}
}

func TestNoOSExitInInternal(t *testing.T) {
	t.Parallel()
	var violations []string
	walkProdGo(t, []string{"internal"}, true, 0, func(relPath, _ string, file *ast.File) {
		osAliases := make(map[string]bool)
		for _, imp := range file.Imports {
			raw, err := strconv.Unquote(imp.Path.Value)
			if err != nil || raw != "os" {
				continue
			}
			alias := "os"
			if imp.Name != nil {
				alias = imp.Name.Name
			}
			if alias != "_" && alias != "." {
				osAliases[alias] = true
			}
		}
		if len(osAliases) == 0 {
			return
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Exit" {
				return true
			}
			if ident, ok := sel.X.(*ast.Ident); ok && osAliases[ident.Name] {
				violations = append(violations, relPath+": forbidden "+ident.Name+".Exit call")
			}
			return true
		})
	})
	if len(violations) > 0 {
		t.Fatalf("os.Exit calls forbidden under internal/:\n%s", strings.Join(violations, "\n"))
	}
}

func TestNoInitFuncInInternal(t *testing.T) {
	t.Parallel()
	var violations []string
	walkProdGo(t, []string{"internal"}, false, 0, func(relPath, _ string, file *ast.File) {
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "init" {
				violations = append(violations, relPath+": forbidden func init()")
			}
		}
	})
	if len(violations) > 0 {
		t.Fatalf("func init() forbidden under internal/:\n%s", strings.Join(violations, "\n"))
	}
}
