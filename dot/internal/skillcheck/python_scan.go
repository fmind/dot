package skillcheck

import (
	"strconv"
	"strings"
)

type multilineHit struct {
	line    int
	snippet string
}

var shellCallNames = map[string]bool{
	"run": true, "Popen": true, "call": true, "check_call": true, "check_output": true,
}

var safeYAMLLoaders = map[string]bool{
	"SafeLoader": true, "CSafeLoader": true, "BaseLoader": true,
}

func isValidDocstringToken(tok pyToken) bool {
	return tok.kind == tokString && tok.isTriple && !tok.isFormatted && !tok.isBytes && !tok.unclosed
}

func findHeaderColon(tokens []pyToken, start int) int {
	depth := 0
	for i := start; i < len(tokens); i++ {
		if tokens[i].kind != tokPunct {
			continue
		}
		switch tokens[i].text {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			if depth > 0 {
				depth--
			}
		case ":":
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func markDocstringToken(docLines map[int]bool, tokens []pyToken, k, firstUnclosed int) {
	if k >= firstUnclosed {
		return
	}
	tok := tokens[k]
	if !isValidDocstringToken(tok) {
		return
	}
	// Reject string expressions like `"""doc""".format(...)` or `"""doc""" + x`.
	if k+1 < len(tokens) && tokens[k+1].line == tok.endLine && tokens[k+1].text != ";" {
		return
	}
	startPure := k == 0 || tokens[k-1].endLine < tok.line
	endPure := k+1 == len(tokens) || tokens[k+1].line > tok.endLine
	if tok.line == tok.endLine {
		if startPure && endPure {
			docLines[tok.line] = true
		}
		return
	}
	if startPure {
		docLines[tok.line] = true
	}
	for ln := tok.line + 1; ln < tok.endLine; ln++ {
		docLines[ln] = true
	}
	if endPure {
		docLines[tok.endLine] = true
	}
}

func suiteHeaderStart(tokens []pyToken, i int) (afterKeyword int, ok bool) {
	if tokens[i].kind != tokIdent {
		return 0, false
	}
	switch tokens[i].text {
	case "def", "class":
		return i + 1, true
	case "async":
		if i+1 < len(tokens) && tokens[i+1].kind == tokIdent && tokens[i+1].text == "def" {
			return i + 2, true
		}
	}
	return 0, false
}

func firstUnclosedToken(tokens []pyToken) int {
	for i, tok := range tokens {
		if tok.unclosed {
			return i
		}
	}
	return len(tokens)
}

func updateBracketDepth(tok pyToken, depth int) int {
	if tok.kind != tokPunct {
		return depth
	}
	switch tok.text {
	case "(", "[", "{":
		return depth + 1
	case ")", "]", "}":
		if depth > 0 {
			return depth - 1
		}
	}
	return depth
}

// pythonDocstringLines returns 1-based line numbers containing pure docstring text only.
// Derived from whole-file tokenization so comments, strings, and non-docstring multiline literals cannot suppress scans.
func pythonDocstringLines(tokens []pyToken) map[int]bool {
	docLines := make(map[int]bool)
	if len(tokens) == 0 {
		return docLines
	}
	firstUnclosed := firstUnclosedToken(tokens)
	markDocstringToken(docLines, tokens, 0, firstUnclosed)
	depth := 0
	for i := range firstUnclosed {
		tok := tokens[i]
		if i == 0 || (depth == 0 && tokens[i-1].endLine < tok.line) {
			if start, ok := suiteHeaderStart(tokens, i); ok {
				if colonIdx := findHeaderColon(tokens, start); colonIdx >= 0 && colonIdx+1 < len(tokens) {
					markDocstringToken(docLines, tokens, colonIdx+1, firstUnclosed)
				}
			}
		}
		depth = updateBracketDepth(tok, depth)
	}
	return docLines
}

func isShellCallStart(tokens []pyToken, i int) (openParen int, ok bool) {
	if i+1 < len(tokens) && shellCallNames[tokens[i].text] && tokens[i+1].text == "(" {
		if i >= 2 && tokens[i-1].text == "." && tokens[i-2].text == "subprocess" {
			return 0, false
		}
		return i + 1, true
	}
	if i+3 < len(tokens) && tokens[i].text == "subprocess" && tokens[i+1].text == "." && tokens[i+3].text == "(" {
		return i + 3, true
	}
	return 0, false
}

func isZeroNumber(s string) bool {
	if s == "" || s[0] < '0' || s[0] > '9' {
		return false
	}
	clean := strings.ReplaceAll(s, "_", "")
	if n, err := strconv.ParseInt(clean, 0, 64); err == nil {
		return n == 0
	}
	if f, err := strconv.ParseFloat(clean, 64); err == nil {
		return f == 0
	}
	return false
}

func unwrapParens(expr []pyToken) []pyToken {
	for len(expr) > 2 && expr[0].text == "(" && expr[len(expr)-1].text == ")" {
		depth := 0
		wrapsAll := true
		hasTopComma := false
		for i, tok := range expr {
			switch tok.text {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				depth--
				if depth == 0 && i != len(expr)-1 {
					wrapsAll = false
				}
			case ",":
				if depth == 1 {
					hasTopComma = true
				}
			}
			if !wrapsAll || hasTopComma {
				break
			}
		}
		if !wrapsAll || hasTopComma || depth != 0 {
			break
		}
		expr = expr[1 : len(expr)-1]
	}
	return expr
}

// isDefinitelyFalsyShellExpr returns true only for literal falsy expressions so unknown expressions fail closed.
func isDefinitelyFalsyShellExpr(expr []pyToken) bool {
	expr = unwrapParens(expr)
	switch len(expr) {
	case 1:
		tok := expr[0]
		switch tok.kind {
		case tokIdent:
			return tok.text == "False" || tok.text == "None"
		case tokString:
			return !tok.isFormatted && tok.text == "STR_EMPTY"
		case tokNumber:
			return isZeroNumber(tok.text)
		default:
			return false
		}
	case 2:
		a, b := expr[0], expr[1]
		if (a.text == "[" && b.text == "]") || (a.text == "(" && b.text == ")") || (a.text == "{" && b.text == "}") {
			return true
		}
		return (a.text == "+" || a.text == "-") && b.kind == tokNumber && isZeroNumber(b.text)
	default:
		return false
	}
}

func shellArgExprEnd(tokens []pyToken, start int) int {
	relDepth := 0
	for k := start; k < len(tokens); k++ {
		switch tokens[k].text {
		case "(", "[", "{":
			relDepth++
		case ")", "]", "}":
			if relDepth == 0 {
				return k
			}
			relDepth--
		case ",":
			if relDepth == 0 {
				return k
			}
		}
	}
	return len(tokens)
}

func isShellKeywordArg(tokens []pyToken, scan int) bool {
	tok := tokens[scan]
	return tok.kind == tokIdent && tok.text == "shell" &&
		(tokens[scan-1].text == "(" || tokens[scan-1].text == ",") &&
		scan+1 < len(tokens) && tokens[scan+1].text == "=" &&
		(scan+2 >= len(tokens) || tokens[scan+2].text != "=")
}

func collectCallSnippet(tokens []pyToken, start, end int) string {
	limit := min(end, start+24)
	parts := make([]string, 0, limit-start)
	for k := start; k < limit; k++ {
		parts = append(parts, tokens[k].text)
	}
	return strings.Join(parts, " ")
}

func callHasRiskyShellArg(tokens []pyToken, openIdx int) (end int, risky bool) {
	depth := 1
	scan := openIdx + 1
	for scan < len(tokens) && depth > 0 {
		switch tokens[scan].text {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
		default:
			if depth == 1 && isShellKeywordArg(tokens, scan) {
				argEnd := shellArgExprEnd(tokens, scan+2)
				if !isDefinitelyFalsyShellExpr(tokens[scan+2 : argEnd]) {
					risky = true
				}
			}
		}
		scan++
	}
	return scan, risky
}

func findMultilineShellTrueCalls(tokens []pyToken) []multilineHit {
	var hits []multilineHit
	for i := range tokens {
		openIdx, ok := isShellCallStart(tokens, i)
		if !ok {
			continue
		}
		end, risky := callHasRiskyShellArg(tokens, openIdx)
		if risky {
			hits = append(hits, multilineHit{line: tokens[i].line, snippet: collectCallSnippet(tokens, i, end)})
		}
	}
	return hits
}

func isSafeYAMLLoaderExpr(expr []pyToken) bool {
	expr = unwrapParens(expr)
	if len(expr) == 1 && expr[0].kind == tokIdent && safeYAMLLoaders[expr[0].text] {
		return true
	}
	return len(expr) == 3 &&
		expr[0].kind == tokIdent &&
		expr[0].text == "yaml" &&
		expr[1].text == "." &&
		expr[2].kind == tokIdent &&
		safeYAMLLoaders[expr[2].text]
}

func yamlLoadCallIsUnsafe(tokens []pyToken, openIdx int) (end int, unsafe bool) {
	depth := 1
	loaderCount := 0
	allSafe := true
	scan := openIdx + 1
	for scan < len(tokens) && depth > 0 {
		switch tokens[scan].text {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
		default:
			tok := tokens[scan]
			if depth == 1 && tok.kind == tokIdent && tok.text == "Loader" &&
				(tokens[scan-1].text == "(" || tokens[scan-1].text == ",") &&
				scan+1 < len(tokens) && tokens[scan+1].text == "=" &&
				(scan+2 >= len(tokens) || tokens[scan+2].text != "=") {
				loaderCount++
				argEnd := shellArgExprEnd(tokens, scan+2)
				if !isSafeYAMLLoaderExpr(tokens[scan+2 : argEnd]) {
					allSafe = false
				}
			}
		}
		scan++
	}
	return scan, depth != 0 || loaderCount != 1 || !allSafe
}

// findUnsafeYAMLLoadCalls inspects comment- and string-stripped Python tokens for yaml.unsafe_load(_all),
// yaml.full_load(_all), and yaml.load/load_all calls lacking a single explicit Loader=SafeLoader|CSafeLoader|BaseLoader argument.
func findUnsafeYAMLLoadCalls(tokens []pyToken) []multilineHit {
	var hits []multilineHit
	for i := 0; i+3 < len(tokens); i++ {
		if tokens[i].kind != tokIdent || tokens[i].text != "yaml" ||
			tokens[i+1].text != "." ||
			tokens[i+2].kind != tokIdent ||
			tokens[i+3].text != "(" {
			continue
		}
		fn := tokens[i+2].text
		switch fn {
		case "unsafe_load", "full_load", "unsafe_load_all", "full_load_all":
			end, _ := yamlLoadCallIsUnsafe(tokens, i+3)
			hits = append(hits, multilineHit{line: tokens[i].line, snippet: collectCallSnippet(tokens, i, end)})
		case "load", "load_all":
			end, unsafe := yamlLoadCallIsUnsafe(tokens, i+3)
			if unsafe {
				hits = append(hits, multilineHit{line: tokens[i].line, snippet: collectCallSnippet(tokens, i, end)})
			}
		}
	}
	return hits
}

func isDotAttrCall(tokens []pyToken, i int, obj, fn string) bool {
	return i+3 < len(tokens) &&
		tokens[i].kind == tokIdent && tokens[i].text == obj &&
		tokens[i+1].text == "." &&
		tokens[i+2].kind == tokIdent && tokens[i+2].text == fn &&
		tokens[i+3].text == "("
}

func findRiskyPythonCalls(tokens []pyToken) (evalHits, b64Hits []multilineHit) {
	for i := range tokens {
		tok := tokens[i]
		if tok.kind != tokIdent {
			continue
		}
		if (tok.text == "eval" || tok.text == "exec") && i+1 < len(tokens) && tokens[i+1].text == "(" {
			evalHits = append(evalHits, multilineHit{line: tok.line, snippet: collectCallSnippet(tokens, i, min(len(tokens), i+8))})
			continue
		}
		if isDotAttrCall(tokens, i, "builtins", "eval") || isDotAttrCall(tokens, i, "builtins", "exec") ||
			isDotAttrCall(tokens, i, "os", "system") || isDotAttrCall(tokens, i, "os", "popen") ||
			isDotAttrCall(tokens, i, "pickle", "load") || isDotAttrCall(tokens, i, "pickle", "loads") {
			evalHits = append(evalHits, multilineHit{line: tok.line, snippet: collectCallSnippet(tokens, i, min(len(tokens), i+10))})
			continue
		}
		switch tok.text {
		case "b64decode", "urlsafe_b64decode", "standard_b64decode":
			if i+1 < len(tokens) && tokens[i+1].text == "(" {
				b64Hits = append(b64Hits, multilineHit{line: tok.line, snippet: collectCallSnippet(tokens, i, min(len(tokens), i+8))})
			}
		case "base64":
			for _, fn := range []string{"b64decode", "urlsafe_b64decode", "standard_b64decode"} {
				if isDotAttrCall(tokens, i, "base64", fn) {
					b64Hits = append(b64Hits, multilineHit{line: tok.line, snippet: collectCallSnippet(tokens, i, min(len(tokens), i+10))})
					break
				}
			}
		}
	}
	return evalHits, b64Hits
}
