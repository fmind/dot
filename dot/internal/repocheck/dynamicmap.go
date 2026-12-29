package repocheck

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/fsx"
)

const dynamicMapMarker = "//allow:dynamic-map"

var (
	skipDynamicMapDirs = map[string]bool{
		"vendor":       true,
		"testdata":     true,
		"tools":        true,
		"dist":         true,
		"bin":          true,
		"claims":       true,
		"node_modules": true,
	}
	allowDynamicMapRe = regexp.MustCompile(`//allow:dynamic-map\s+\S`)
)

// DynamicMapViolation records one unannotated map[K]any or map[K]interface{} occurrence.
type DynamicMapViolation struct {
	Path string
	Line int
}

func isDynamicMap(mt *ast.MapType) bool {
	switch v := mt.Value.(type) {
	case *ast.Ident:
		return v.Name == "any"
	case *ast.InterfaceType:
		return v.Methods == nil || len(v.Methods.List) == 0
	default:
		return false
	}
}

func buildAnnotatedLineSet(fset *token.FileSet, comments []*ast.CommentGroup) map[int]bool {
	var annotated map[int]bool
	for _, cg := range comments {
		for _, c := range cg.List {
			if !strings.Contains(c.Text, dynamicMapMarker) || !allowDynamicMapRe.MatchString(c.Text) {
				continue
			}
			if annotated == nil {
				annotated = make(map[int]bool)
			}
			line := fset.Position(c.Pos()).Line
			annotated[line] = true
			annotated[line+1] = true
		}
	}
	return annotated
}

func scanDynamicMapsFile(fset *token.FileSet, rootFS *os.Root, p string) ([]DynamicMapViolation, error) {
	rel := filepath.ToSlash(p)
	src, err := fsx.ReadRootFileBounded(rootFS, filepath.FromSlash(p), maxRepoCheckFileBytes)
	if err != nil {
		return nil, err
	}
	file, err := parser.ParseFile(fset, rel, src, parser.ParseComments)
	if err != nil {
		return nil, nil //nolint:nilerr // syntax errors are reported by go vet/golangci-lint
	}
	annotated := buildAnnotatedLineSet(fset, file.Comments)
	var found []DynamicMapViolation
	ast.Inspect(file, func(n ast.Node) bool {
		mt, ok := n.(*ast.MapType)
		if !ok || !isDynamicMap(mt) {
			return true
		}
		line := fset.Position(mt.Pos()).Line
		if !annotated[line] {
			found = append(found, DynamicMapViolation{Path: rel, Line: line})
		}
		return true
	})
	return found, nil
}

// CheckDynamicMaps scans production Go files under dir for unannotated map[K]any or map[K]interface{}.
func CheckDynamicMaps(dir string) ([]DynamicMapViolation, error) {
	rootFS, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rootFS.Close() }()
	fset := token.NewFileSet()
	var violations []DynamicMapViolation
	err = fs.WalkDir(rootFS.FS(), ".", func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if p != "." && (strings.HasPrefix(name, ".") || skipDynamicMapDirs[name]) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		found, serr := scanDynamicMapsFile(fset, rootFS, p)
		if serr != nil {
			return serr
		}
		violations = append(violations, found...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(violations, func(a, b DynamicMapViolation) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line))
	})
	return violations, nil
}

// FormatDynamicMapViolations renders violations as a concise, actionable error message.
func FormatDynamicMapViolations(violations []DynamicMapViolation) string {
	limit := min(len(violations), 3)
	sites := make([]string, limit)
	for i := range limit {
		sites[i] = fmt.Sprintf("%s:%d", violations[i].Path, violations[i].Line)
	}
	return fmt.Sprintf("%d unannotated map[K]any/interface{} in production Go (e.g. %s; use typed structs or %s <reason>)",
		len(violations), strings.Join(sites, ", "), dynamicMapMarker)
}
