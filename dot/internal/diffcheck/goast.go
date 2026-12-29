package diffcheck

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strings"
)

var nolintCommentRe = regexp.MustCompile(`^(?://|/\*)\s*(?:nolint|#nosec)\b`)

func shouldInspectLine(line int, addedLines map[int]bool) bool {
	return addedLines == nil || addedLines[line]
}

// InspectGoSource parses Go source with go/parser to detect nolint directives and test skips without string false positives.
// When addedLines is nil, all lines in the file are inspected (for untracked files).
func InspectGoSource(rel, content string, addedLines map[int]bool) []Finding {
	isTest := isGoTestFile(rel)
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, rel, content, parser.ParseComments)
	if err != nil {
		return inspectGoFallback(rel, content, addedLines, isTest)
	}
	var out []Finding
	seen := make(map[string]struct{})
	add := func(line int, kind, detail string) {
		key := fmt.Sprintf("%d:%s", line, kind)
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		out = append(out, Finding{Path: rel, Kind: kind, Detail: fmt.Sprintf("L%d: %s", line, strings.TrimSpace(detail))})
	}
	supKind := "lint_suppression"
	if isTest {
		supKind = "test_suppression"
	}
	for _, cg := range file.Comments {
		for _, c := range cg.List {
			line := fset.Position(c.Pos()).Line
			if shouldInspectLine(line, addedLines) && nolintCommentRe.MatchString(c.Text) {
				add(line, supKind, c.Text)
			}
		}
	}
	if !isTest {
		return out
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
		switch sel.Sel.Name {
		case "Skip", "Skipf", "SkipNow":
		default:
			return true
		}
		ident, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		line := fset.Position(call.Pos()).Line
		if shouldInspectLine(line, addedLines) {
			add(line, "test_suppression", ident.Name+"."+sel.Sel.Name+"()")
		}
		return true
	})
	return out
}

func inspectGoFallback(rel, content string, addedLines map[int]bool, isTest bool) []Finding {
	kind := "lint_suppression"
	re := goNolintRe
	if isTest {
		kind = "test_suppression"
		re = goTestBadRe
	}
	var out []Finding
	for i, line := range strings.Split(content, "\n") {
		lineNo := i + 1
		if !shouldInspectLine(lineNo, addedLines) {
			continue
		}
		line = strings.TrimSuffix(line, "\r")
		if re.MatchString(stripGoLine(line)) {
			out = append(out, Finding{
				Path:   rel,
				Kind:   kind,
				Detail: fmt.Sprintf("L%d: %s", lineNo, strings.TrimSpace(line)),
			})
		}
	}
	return out
}
