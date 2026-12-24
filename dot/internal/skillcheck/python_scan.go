package skillcheck

import (
	"strconv"
	"strings"
	"unicode"
)

type multilineHit struct {
	line    int
	snippet string
}

type pyTokenKind uint8

const (
	tokIdent pyTokenKind = iota
	tokString
	tokNumber
	tokPunct
)

type pyToken struct {
	kind        pyTokenKind
	text        string
	line        int
	endLine     int
	isTriple    bool
	isFormatted bool
	isBytes     bool
	unclosed    bool
}

const maxFStringDepth = 32

type pyLexer struct {
	runes         []rune
	tokens        []pyToken
	depth         int
	depthExceeded bool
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

func tokenizePython(text string) (tokens []pyToken, depthExceeded bool) {
	l := &pyLexer{runes: []rune(text)}
	line := 1
	for i := 0; i < len(l.runes); {
		i, line = l.scanNext(i, line)
	}
	return l.tokens, l.depthExceeded
}

func advanceNewline(runes []rune, i, line int) (nextIdx, newLine int) {
	if runes[i] == '\r' && i+1 < len(runes) && runes[i+1] == '\n' {
		i++
	}
	return i + 1, line + 1
}

func toLowerASCII(r rune) rune {
	if r >= 'A' && r <= 'Z' {
		return r + ('a' - 'A')
	}
	return r
}

func isStringPrefixPair(a, b rune) bool {
	return (a == 'f' && b == 'r') || (a == 'r' && b == 'f') ||
		(a == 't' && b == 'r') || (a == 'r' && b == 't') ||
		(a == 'b' && b == 'r') || (a == 'r' && b == 'b')
}

func matchStringPrefix(runes []rune, i int) (prefixLen int, isFormatted, isBytes, ok bool) {
	if i >= len(runes) {
		return 0, false, false, false
	}
	c0 := toLowerASCII(runes[i])
	if c0 != 'r' && c0 != 'u' && c0 != 'b' && c0 != 'f' && c0 != 't' {
		return 0, false, false, false
	}
	if i+1 < len(runes) && (runes[i+1] == '\'' || runes[i+1] == '"') {
		return 1, c0 == 'f' || c0 == 't', c0 == 'b', true
	}
	if i+2 < len(runes) && (runes[i+2] == '\'' || runes[i+2] == '"') {
		c1 := toLowerASCII(runes[i+1])
		if isStringPrefixPair(c0, c1) {
			return 2, c0 == 'f' || c1 == 'f' || c0 == 't' || c1 == 't', c0 == 'b' || c1 == 'b', true
		}
	}
	return 0, false, false, false
}

func stringPlaceholder(nonEmpty bool) string {
	if nonEmpty {
		return "STR_NONEMPTY"
	}
	return "STR_EMPTY"
}

func (l *pyLexer) scanString(i, line, prefixLen int, isFormatted, isBytes bool) (nextIdx, newLine int) {
	qStart := i + prefixLen
	if isFormatted {
		tokIdx := len(l.tokens)
		l.tokens = append(l.tokens, pyToken{})
		next, nl, isTriple, nonEmpty, closed := l.scanFormattedString(qStart, line)
		l.tokens[tokIdx] = pyToken{
			kind:        tokString,
			text:        stringPlaceholder(nonEmpty),
			line:        line,
			endLine:     nl,
			isTriple:    isTriple,
			isFormatted: true,
			isBytes:     isBytes,
			unclosed:    !closed,
		}
		return next, nl
	}
	next, nl, isTriple, nonEmpty, closed := skipPythonString(l.runes, qStart, line)
	l.tokens = append(l.tokens, pyToken{
		kind:        tokString,
		text:        stringPlaceholder(nonEmpty),
		line:        line,
		endLine:     nl,
		isTriple:    isTriple,
		isFormatted: false,
		isBytes:     isBytes,
		unclosed:    !closed,
	})
	return next, nl
}

func (l *pyLexer) scanNext(i, line int) (nextIdx, newLine int) {
	r := l.runes[i]
	if r == '\r' || r == '\n' {
		return advanceNewline(l.runes, i, line)
	}
	if unicode.IsSpace(r) {
		return i + 1, line
	}
	if r == '#' {
		return skipPythonComment(l.runes, i), line
	}
	if r == '\'' || r == '"' {
		return l.scanString(i, line, 0, false, false)
	}
	if pLen, isF, isB, isPrefixed := matchStringPrefix(l.runes, i); isPrefixed {
		return l.scanString(i, line, pLen, isF, isB)
	}
	if isIdentStart(r) {
		j := scanWhile(l.runes, i+1, isIdentPart)
		l.tokens = append(l.tokens, pyToken{kind: tokIdent, text: string(l.runes[i:j]), line: line, endLine: line})
		return j, line
	}
	if r >= '0' && r <= '9' {
		j := scanWhile(l.runes, i+1, isNumPart)
		l.tokens = append(l.tokens, pyToken{kind: tokNumber, text: string(l.runes[i:j]), line: line, endLine: line})
		return j, line
	}
	l.tokens = append(l.tokens, pyToken{kind: tokPunct, text: string(r), line: line, endLine: line})
	return i + 1, line
}

func isTripleAt(runes []rune, i int, q rune) bool {
	return i+2 < len(runes) && runes[i] == q && runes[i+1] == q && runes[i+2] == q
}

func isEscapedBrace(runes []rune, i int, brace rune) bool {
	return runes[i] == brace && i+1 < len(runes) && runes[i+1] == brace
}

func closingQuoteLen(runes []rune, i int, q rune, isTriple bool) int {
	if isTriple && isTripleAt(runes, i, q) {
		return 3
	}
	if !isTriple && runes[i] == q {
		return 1
	}
	return 0
}

func (l *pyLexer) skipFStringBackslash(i, line int) (nextIdx, newLine int) {
	// Python only escapes f-string/t-string braces by doubling ({{ / }}), never backslash.
	if i+1 < len(l.runes) && (l.runes[i+1] == '{' || l.runes[i+1] == '}') {
		return i + 1, line
	}
	return skipEscapedRune(l.runes, i, line)
}

func (l *pyLexer) scanFormattedString(qStart, line int) (nextIdx, newLine int, isTriple, nonEmpty, closed bool) {
	if l.depth >= maxFStringDepth {
		l.depthExceeded = true
		return len(l.runes), line, false, true, false
	}
	l.depth++
	defer func() { l.depth-- }()

	q := l.runes[qStart]
	i := qStart + 1
	if isTripleAt(l.runes, qStart, q) {
		isTriple = true
		i = qStart + 3
	}
	for i < len(l.runes) {
		r := l.runes[i]
		if r == '\\' {
			i, line = l.skipFStringBackslash(i, line)
			nonEmpty = true
			continue
		}
		if r == '\r' || r == '\n' {
			if !isTriple {
				return i, line, false, nonEmpty, false
			}
			i, line = advanceNewline(l.runes, i, line)
			nonEmpty = true
			continue
		}
		if isEscapedBrace(l.runes, i, '{') || isEscapedBrace(l.runes, i, '}') {
			i += 2
			nonEmpty = true
			continue
		}
		if r == '{' {
			var exprClosed bool
			i, line, exprClosed = l.skipFStringExpr(i+1, line, q, isTriple)
			if !exprClosed {
				return i, line, isTriple, true, false
			}
			nonEmpty = true
			continue
		}
		if n := closingQuoteLen(l.runes, i, q, isTriple); n > 0 {
			return i + n, line, isTriple, nonEmpty, true
		}
		nonEmpty = true
		i++
	}
	return i, line, isTriple, nonEmpty, false
}

func (l *pyLexer) skipFStringExpr(start, line int, q rune, isTriple bool) (nextIdx, newLine int, closed bool) {
	if l.depth >= maxFStringDepth {
		l.depthExceeded = true
		return len(l.runes), line, false
	}
	l.depth++
	defer func() { l.depth-- }()
	exprDepth := 0
	for i := start; i < len(l.runes); {
		r := l.runes[i]
		if r == '\r' || r == '\n' {
			i, line = advanceNewline(l.runes, i, line)
			continue
		}
		if r == '}' {
			if exprDepth == 0 {
				return i + 1, line, true
			}
			exprDepth--
			i, line = l.scanNext(i, line)
			continue
		}
		if exprDepth == 0 && r == ':' {
			return l.skipFStringFormatSpec(i+1, line, q, isTriple)
		}
		if exprDepth == 0 && r == '!' && i+1 < len(l.runes) && (l.runes[i+1] == 'r' || l.runes[i+1] == 's' || l.runes[i+1] == 'a') {
			i += 2
			continue
		}
		if r == '(' || r == '[' || r == '{' {
			exprDepth++
		} else if (r == ')' || r == ']') && exprDepth > 0 {
			exprDepth--
		}
		i, line = l.scanNext(i, line)
	}
	return len(l.runes), line, false
}

func (l *pyLexer) skipFStringFormatSpec(start, line int, q rune, isTriple bool) (nextIdx, newLine int, closed bool) {
	for i := start; i < len(l.runes); {
		r := l.runes[i]
		if r == '\\' {
			i, line = l.skipFStringBackslash(i, line)
			continue
		}
		if r == '\r' || r == '\n' {
			if !isTriple {
				return i, line, false
			}
			i, line = advanceNewline(l.runes, i, line)
			continue
		}
		if closingQuoteLen(l.runes, i, q, isTriple) > 0 {
			return i, line, false
		}
		if r == '{' {
			if i+1 < len(l.runes) && l.runes[i+1] == '{' {
				i += 2
				continue
			}
			var innerClosed bool
			i, line, innerClosed = l.skipFStringExpr(i+1, line, q, isTriple)
			if !innerClosed {
				return i, line, false
			}
			continue
		}
		if r == '}' {
			return i + 1, line, true
		}
		i++
	}
	return len(l.runes), line, false
}

func scanWhile(runes []rune, start int, pred func(rune) bool) int {
	j := start
	for j < len(runes) && pred(runes[j]) {
		j++
	}
	return j
}

func isNumPart(r rune) bool {
	return (r >= '0' && r <= '9') ||
		(r >= 'a' && r <= 'f') ||
		(r >= 'A' && r <= 'F') ||
		r == '.' || r == '_' || r == 'x' || r == 'X' || r == 'o' || r == 'O'
}

func skipPythonComment(runes []rune, i int) int {
	for i < len(runes) && runes[i] != '\n' && runes[i] != '\r' {
		i++
	}
	return i
}

func skipEscapedRune(runes []rune, i, line int) (nextIdx, newLine int) {
	if i+1 >= len(runes) {
		return i + 1, line
	}
	if runes[i+1] == '\r' || runes[i+1] == '\n' {
		return advanceNewline(runes, i+1, line)
	}
	return i + 2, line
}

func skipTripleQuotedString(runes []rune, q rune, start, line int) (nextIdx, newLine int, nonEmpty, closed bool) {
	i := start
	for i < len(runes) {
		r := runes[i]
		if r == '\\' {
			i, line = skipEscapedRune(runes, i, line)
			nonEmpty = true
			continue
		}
		if r == '\r' || r == '\n' {
			i, line = advanceNewline(runes, i, line)
			nonEmpty = true
			continue
		}
		if isTripleAt(runes, i, q) {
			return i + 3, line, nonEmpty, true
		}
		nonEmpty = true
		i++
	}
	return i, line, nonEmpty, false
}

func skipSingleQuotedString(runes []rune, q rune, start, line int) (nextIdx, newLine int, nonEmpty, closed bool) {
	for i := start; i < len(runes); {
		r := runes[i]
		if r == '\\' {
			i, line = skipEscapedRune(runes, i, line)
			nonEmpty = true
			continue
		}
		if r == q {
			return i + 1, line, nonEmpty, true
		}
		if r == '\n' || r == '\r' {
			return i, line, nonEmpty, false
		}
		nonEmpty = true
		i++
	}
	return len(runes), line, nonEmpty, false
}

func skipPythonString(runes []rune, i, line int) (nextIdx, newLine int, isTriple, nonEmpty, closed bool) {
	q := runes[i]
	if isTripleAt(runes, i, q) {
		next, nl, has, ok := skipTripleQuotedString(runes, q, i+3, line)
		return next, nl, true, has, ok
	}
	next, nl, has, ok := skipSingleQuotedString(runes, q, i+1, line)
	return next, nl, false, has, ok
}

func isIdentStart(r rune) bool {
	return (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || r == '_' || unicode.IsLetter(r)
}

func isIdentPart(r rune) bool {
	return isIdentStart(r) || (r >= '0' && r <= '9') || unicode.IsDigit(r) ||
		unicode.Is(unicode.Pc, r) || unicode.Is(unicode.Nl, r) ||
		unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r)
}

func isShellCallStart(tokens []pyToken, i int) (openParen int, ok bool) {
	if i+1 < len(tokens) && shellCallNames[tokens[i].text] && tokens[i+1].text == "(" {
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
