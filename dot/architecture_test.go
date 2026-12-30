package dot_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const modulePrefix = "github.com/fmind/dot/dot/"

func classifyPkg(rel string) (layer int, ok bool) {
	switch rel {
	case "internal/buildinfo", "internal/errs", "internal/fsx", "internal/jsonc", "internal/yamlx":
		return 0, true
	case "internal/miseutil", "internal/policy", "internal/report":
		return 10, true
	case "internal/config", "internal/runner":
		return 20, true
	case "internal/runctx":
		return 25, true
	case "internal/app", "internal/secret":
		return 30, true
	case "internal/auth",
		"internal/configsync",
		"internal/contextbudget",
		"internal/harness",
		"internal/privacy",
		"internal/repo",
		"internal/tool/gws":
		return 40, true
	case "internal/repocheck", "internal/review", "internal/trust":
		return 50, true
	case "internal/doctor":
		return 60, true
	case "cmd/dot", "cmd/dot-ops":
		return 70, true
	default:
		return 0, false
	}
}

func walkProdGo(t *testing.T, roots []string, skipTestkit bool, fn func(relPath, relDir string, imports []string)) {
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
			file, parseErr := parser.ParseFile(fset, p, nil, parser.ImportsOnly)
			if parseErr != nil {
				return parseErr
			}
			imps := make([]string, 0, len(file.Imports))
			for _, imp := range file.Imports {
				imps = append(imps, imp.Path.Value)
			}
			fn(slash, filepath.ToSlash(filepath.Dir(p)), imps)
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
	switch dstRel {
	case "internal/app", "internal/config", "internal/policy":
		return relPath + ": standalone tool package must not import " + dstRel
	}
	if dstLayer >= 40 && !strings.HasPrefix(srcDir, dstRel+"/") {
		return relPath + ": standalone tool package " + srcDir + " must not import " + dstRel
	}
	return ""
}

func checkConfigFreeImport(relPath, srcDir, dstRel string) string {
	if srcDir != "internal/runctx" && srcDir != "internal/secret" {
		return ""
	}
	if dstRel == "internal/config" || dstRel == "internal/policy" {
		return relPath + ": config-free package " + srcDir + " must not import " + dstRel
	}
	return ""
}

func TestPackageImportDAG(t *testing.T) {
	t.Parallel()
	var violations []string
	walkProdGo(t, []string{"cmd", "internal"}, true, func(relPath, relDir string, imports []string) {
		srcLayer, ok := classifyPkg(relDir)
		if !ok {
			violations = append(violations, relPath+": unclassified package "+relDir)
			return
		}
		for _, impPath := range imports {
			raw, err := strconv.Unquote(impPath)
			if err != nil {
				violations = append(violations, relPath+": bad import "+impPath)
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
			if msg := checkConfigFreeImport(relPath, relDir, dstRel); msg != "" {
				violations = append(violations, msg)
			}
		}
	})

	// Keep internal/testkit on low-level seams (layers <= 20) so tests across all packages can import it cycle-free.
	walkProdGo(t, []string{"internal/testkit"}, false, func(relPath, _ string, imports []string) {
		for _, impPath := range imports {
			raw, err := strconv.Unquote(impPath)
			if err != nil {
				violations = append(violations, relPath+": bad import "+impPath)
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

func TestNoDirectYAMLUnmarshal(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	var violations []string
	for _, root := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			slash := filepath.ToSlash(p)
			if d.IsDir() {
				if slash == "internal/yamlx" || slash == "internal/testkit" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
				return nil
			}
			file, parseErr := parser.ParseFile(fset, p, nil, 0)
			if parseErr != nil {
				return parseErr
			}
			yamlAliases := make(map[string]bool)
			for _, imp := range file.Imports {
				raw, _ := strconv.Unquote(imp.Path.Value)
				if raw != "go.yaml.in/yaml/v4" {
					continue
				}
				alias := "yaml"
				if imp.Name != nil && imp.Name.Name != "_" && imp.Name.Name != "." {
					alias = imp.Name.Name
				}
				yamlAliases[alias] = true
			}
			if len(yamlAliases) == 0 {
				return nil
			}
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				ident, ok := sel.X.(*ast.Ident)
				if !ok || !yamlAliases[ident.Name] {
					return true
				}
				switch sel.Sel.Name {
				case "Unmarshal", "NewDecoder", "NewLoader":
					pos := fset.Position(call.Pos())
					violations = append(violations, slash+":"+strconv.Itoa(pos.Line)+": direct "+ident.Name+"."+sel.Sel.Name+" outside internal/yamlx")
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(violations) > 0 {
		t.Fatalf("direct YAML decode violations:\n%s", strings.Join(violations, "\n"))
	}
}

func TestRepocheckDotCLIPatternParity(t *testing.T) {
	t.Parallel()
	mainSrc, err := os.ReadFile("cmd/dot/main.go")
	if err != nil {
		t.Fatal(err)
	}
	alignSrc, err := os.ReadFile("internal/repocheck/alignment.go")
	if err != nil {
		t.Fatal(err)
	}
	// Parse top-level command names both from main.go's Commands doc block and live Commands: []*cli.Command{...} registration.
	cmdLineRe := regexp.MustCompile(`(?m)^//\t([a-z][a-z0-9-]*)\s{2,}`)
	docMatches := cmdLineRe.FindAllStringSubmatch(string(mainSrc), -1)
	docCommands := make([]string, 0, len(docMatches))
	for _, m := range docMatches {
		docCommands = append(docCommands, m[1])
	}
	cmdCallRe := regexp.MustCompile(`(?m)^\t{3}([a-z][a-z0-9-]*)Cmd\(`)
	liveMatches := cmdCallRe.FindAllStringSubmatch(string(mainSrc), -1)
	liveCommands := make([]string, 0, len(liveMatches))
	for _, m := range liveMatches {
		liveCommands = append(liveCommands, m[1])
	}
	slices.Sort(docCommands)
	slices.Sort(liveCommands)
	if len(liveCommands) == 0 {
		t.Fatal("failed to extract registered top-level commands from cmd/dot/main.go")
	}
	if !slices.Equal(docCommands, liveCommands) {
		t.Fatalf("cmd/dot/main.go doc commands %v != registered commands %v", docCommands, liveCommands)
	}
	commands := slices.Clone(liveCommands)
	if !slices.Contains(commands, "completion") {
		commands = append(commands, "completion")
	}
	slices.Sort(commands)
	alignText := string(alignSrc)
	for _, varName := range []string{"dotCLICmdRe", "dotCLIArgvRe"} {
		re := regexp.MustCompile(varName + `[^\n]*\((?:\?:)?check\|[^)]+\)`)
		match := re.FindString(alignText)
		if match == "" {
			t.Fatalf("could not locate %s alternation in internal/repocheck/alignment.go", varName)
		}
		for _, cmd := range commands {
			if !regexp.MustCompile(`(?:[|(:])` + regexp.QuoteMeta(cmd) + `(?:[|)])`).MatchString(match) {
				t.Errorf("%s in internal/repocheck/alignment.go is missing top-level command %q", varName, cmd)
			}
		}
	}
}
