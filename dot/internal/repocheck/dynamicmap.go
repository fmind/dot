package repocheck

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const dynamicMapMarker = "//allow:dynamic-map"

var (
	skipDynamicMapDirs = map[string]bool{
		"vendor":   true,
		"testdata": true,
		"tools":    true,
		"dist":     true,
		"bin":      true,
		"claims":   true,
	}
	allowDynamicMapRe = regexp.MustCompile(`//allow:dynamic-map\s+\S`)
)

// DynamicMapViolation records one unannotated map[string]any or map[string]interface{} occurrence.
type DynamicMapViolation struct {
	Path string
	Line int
}

func isStringAnyMap(mt *ast.MapType) bool {
	key, ok := mt.Key.(*ast.Ident)
	if !ok || key.Name != "string" {
		return false
	}
	switch v := mt.Value.(type) {
	case *ast.Ident:
		return v.Name == "any"
	case *ast.InterfaceType:
		return v.Methods == nil || len(v.Methods.List) == 0
	default:
		return false
	}
}

func hasDynamicMapAnnotation(fset *token.FileSet, comments []*ast.CommentGroup, line int) bool {
	for _, cg := range comments {
		for _, c := range cg.List {
			cLine := fset.Position(c.Pos()).Line
			if cLine == line || cLine == line-1 {
				if allowDynamicMapRe.MatchString(c.Text) {
					return true
				}
			}
		}
	}
	return false
}

func scanDynamicMapsFile(fset *token.FileSet, dir, p string) ([]DynamicMapViolation, error) {
	src, err := os.ReadFile(p) //nolint:gosec // scans caller-selected repository tree
	if err != nil {
		return nil, err
	}
	file, err := parser.ParseFile(fset, p, src, parser.ParseComments)
	if err != nil {
		return nil, nil //nolint:nilerr // syntax errors are reported by go vet/golangci-lint
	}
	rel, rerr := filepath.Rel(dir, p)
	if rerr != nil {
		rel = p
	}
	rel = filepath.ToSlash(rel)
	var found []DynamicMapViolation
	ast.Inspect(file, func(n ast.Node) bool {
		mt, ok := n.(*ast.MapType)
		if !ok || !isStringAnyMap(mt) {
			return true
		}
		line := fset.Position(mt.Pos()).Line
		if !hasDynamicMapAnnotation(fset, file.Comments, line) {
			found = append(found, DynamicMapViolation{Path: rel, Line: line})
		}
		return true
	})
	return found, nil
}

// CheckDynamicMaps scans production Go files under dir for unannotated map[string]any or map[string]interface{}.
func CheckDynamicMaps(dir string) ([]DynamicMapViolation, error) {
	fset := token.NewFileSet()
	var violations []DynamicMapViolation
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		name := d.Name()
		if d.IsDir() {
			if p != dir && (strings.HasPrefix(name, ".") || skipDynamicMapDirs[name]) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		found, serr := scanDynamicMapsFile(fset, dir, p)
		if serr != nil {
			return serr
		}
		violations = append(violations, found...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(violations, func(i, j int) bool {
		if violations[i].Path != violations[j].Path {
			return violations[i].Path < violations[j].Path
		}
		return violations[i].Line < violations[j].Line
	})
	return violations, nil
}

func formatDynamicMapDrift(violations []DynamicMapViolation) string {
	limit := min(len(violations), 3)
	sites := make([]string, limit)
	for i := range limit {
		sites[i] = fmt.Sprintf("%s:%d", violations[i].Path, violations[i].Line)
	}
	return fmt.Sprintf("%d unannotated map[string]any/interface{} in production Go (e.g. %s; use typed structs or %s <reason>)",
		len(violations), strings.Join(sites, ", "), dynamicMapMarker)
}
