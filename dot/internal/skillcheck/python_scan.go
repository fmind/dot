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

type pyToken struct {
	text string
	line int
}

type docScanner struct {
	docLines     map[int]bool
	expectDoc    bool
	inHeader     bool
	parenDepth   int
	inDoc        bool
	quote        string
	docStartLine int
	docStartPure bool
}

func (d *docScanner) finishDocLine(line string, lineNo int) {
	endIdx := strings.Index(line, d.quote)
	if endIdx < 0 {
		d.docLines[lineNo] = true
		return
	}
	docEndPure := strings.TrimSpace(line[endIdx+3:]) == ""
	if d.docStartPure && docEndPure {
		d.docLines[lineNo] = true
	} else {
		for ln := d.docStartLine + 1; ln < lineNo; ln++ {
			d.docLines[ln] = true
		}
	}
	d.inDoc = false
	d.expectDoc = false
}

func skipHeaderString(s string, start int) int {
	q := s[start]
	for i := start + 1; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			continue
		}
		if s[i] == q {
			return i
		}
	}
	return len(s) - 1
}

// scanHeaderColon advances paren/bracket/brace depth across a Python def/class header line
// and returns the index of the closing header colon at depth 0, or -1 if the header continues.
func scanHeaderColon(s string, depth int) (nextDepth, colonIdx int) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '#':
			return depth, -1
		case '\'', '"':
			i = skipHeaderString(s, i)
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case ':':
			if depth == 0 {
				return 0, i
			}
		}
	}
	return depth, -1
}

func (d *docScanner) handleHeaderLine(trimmed string, lineNo int) {
	depth, colonIdx := scanHeaderColon(trimmed, d.parenDepth)
	d.parenDepth = depth
	if colonIdx < 0 {
		d.inHeader = true
		d.expectDoc = false
		return
	}
	d.inHeader = false
	d.parenDepth = 0
	after := strings.TrimSpace(trimmed[colonIdx+1:])
	if after == "" || strings.HasPrefix(after, "#") {
		d.expectDoc = true
		return
	}
	idx := findInlineTripleQuote(after)
	if idx >= 0 {
		// Same-line docstring like `def f(): """doc"""; eval("1+1")` is never pure.
		q := after[idx : idx+3]
		if !strings.Contains(after[idx+3:], q) {
			d.inDoc = true
			d.quote = q
			d.docStartLine = lineNo
			d.docStartPure = false
		}
	}
	d.expectDoc = false
}

func (d *docScanner) stepLine(line string, lineNo int) {
	if d.inDoc {
		d.finishDocLine(line, lineNo)
		return
	}
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return
	}
	if d.inHeader {
		d.handleHeaderLine(trimmed, lineNo)
		return
	}
	if isPythonHeaderLine(trimmed) {
		d.parenDepth = 0
		d.handleHeaderLine(trimmed, lineNo)
		return
	}
	if !d.expectDoc {
		return
	}
	q, rest := leadingTripleQuote(trimmed)
	d.expectDoc = false
	if q == "" {
		return
	}
	if endIdx := strings.Index(rest, q); endIdx >= 0 {
		if strings.TrimSpace(rest[endIdx+3:]) == "" {
			d.docLines[lineNo] = true
		}
		return
	}
	d.inDoc = true
	d.quote = q
	d.docStartLine = lineNo
	d.docStartPure = true
	d.docLines[lineNo] = true
}

func isPythonHeaderLine(trimmed string) bool {
	return strings.HasPrefix(trimmed, "def ") || strings.HasPrefix(trimmed, "async def ") || strings.HasPrefix(trimmed, "class ")
}

// pythonDocstringLines returns 1-based line numbers containing pure docstring text only.
// Lines with code before the opening quotes or after the closing quotes are excluded.
func pythonDocstringLines(text string) map[int]bool {
	d := &docScanner{
		docLines:  make(map[int]bool),
		expectDoc: true,
	}
	for i, line := range lineSplitRE.Split(text, -1) {
		d.stepLine(line, i+1)
	}
	return d.docLines
}

// leadingTripleQuote recognizes plain, raw (r/R), and unicode (u/U) triple-quoted docstrings.
// Formatted (f/fr) and byte (b/br) literals are excluded because f-strings evaluate expressions.
func leadingTripleQuote(trimmed string) (quote, rest string) {
	s := trimmed
	if len(s) >= 4 && (s[0] == 'r' || s[0] == 'R' || s[0] == 'u' || s[0] == 'U') {
		s = s[1:]
	}
	if strings.HasPrefix(s, `"""`) {
		return `"""`, s[3:]
	}
	if strings.HasPrefix(s, `'''`) {
		return `'''`, s[3:]
	}
	return "", ""
}

func findInlineTripleQuote(s string) int {
	for _, q := range []string{`"""`, `'''`} {
		if idx := strings.Index(s, q); idx >= 0 {
			return idx
		}
	}
	return -1
}

var shellCallNames = map[string]bool{
	"run": true, "Popen": true, "call": true, "check_call": true, "check_output": true,
}

func tokenizePython(text string) []pyToken {
	var tokens []pyToken
	runes := []rune(text)
	line := 1
	for i := 0; i < len(runes); {
		var tok pyToken
		var ok bool
		i, line, tok, ok = readNextToken(runes, i, line)
		if ok {
			tokens = append(tokens, tok)
		}
	}
	return tokens
}

func advanceNewline(runes []rune, i, line int) (nextIdx, newLine int) {
	if runes[i] == '\r' && i+1 < len(runes) && runes[i+1] == '\n' {
		i++
	}
	return i + 1, line + 1
}

func readNextToken(runes []rune, i, line int) (nextIdx, newLine int, tok pyToken, ok bool) {
	r := runes[i]
	if r == '\r' || r == '\n' {
		next, nl := advanceNewline(runes, i, line)
		return next, nl, pyToken{}, false
	}
	if unicode.IsSpace(r) {
		return i + 1, line, pyToken{}, false
	}
	if r == '#' {
		return skipPythonComment(runes, i), line, pyToken{}, false
	}
	if r == '\'' || r == '"' {
		next, nl, nonEmpty := skipPythonString(runes, i, line)
		tokText := "STR_EMPTY"
		if nonEmpty {
			tokText = "STR_NONEMPTY"
		}
		return next, nl, pyToken{text: tokText, line: line}, true
	}
	if isIdentStart(r) {
		j := scanWhile(runes, i+1, isIdentPart)
		return j, line, pyToken{text: string(runes[i:j]), line: line}, true
	}
	if r >= '0' && r <= '9' {
		j := scanWhile(runes, i+1, isNumPart)
		return j, line, pyToken{text: string(runes[i:j]), line: line}, true
	}
	return i + 1, line, pyToken{text: string(r), line: line}, true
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

func skipTripleQuotedString(runes []rune, q rune, start, line int) (nextIdx, newLine int) {
	i := start
	for i < len(runes) {
		r := runes[i]
		if r == '\\' && i+1 < len(runes) {
			i += 2
			continue
		}
		if r == '\r' || r == '\n' {
			i, line = advanceNewline(runes, i, line)
			continue
		}
		if i+2 < len(runes) && r == q && runes[i+1] == q && runes[i+2] == q {
			return i + 3, line
		}
		i++
	}
	return i, line
}

func skipSingleQuotedString(runes []rune, q rune, start, line int) (nextIdx, newLine int) {
	for i := start; i < len(runes); {
		r := runes[i]
		if r == '\\' && i+1 < len(runes) {
			i += 2
			continue
		}
		if r == q {
			return i + 1, line
		}
		if r == '\n' || r == '\r' {
			return i, line
		}
		i++
	}
	return len(runes), line
}

func skipPythonString(runes []rune, i, line int) (nextIdx, newLine int, nonEmpty bool) {
	q := runes[i]
	if i+2 < len(runes) && runes[i+1] == q && runes[i+2] == q {
		next, nl := skipTripleQuotedString(runes, q, i+3, line)
		return next, nl, next > i+6
	}
	next, nl := skipSingleQuotedString(runes, q, i+1, line)
	return next, nl, next > i+2
}

func isIdentStart(r rune) bool {
	return (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || r == '_'
}

func isIdentPart(r rune) bool {
	return isIdentStart(r) || (r >= '0' && r <= '9')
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

func isTruthyShellValue(s string) bool {
	if s == "True" || s == "STR_NONEMPTY" {
		return true
	}
	if s == "" || s[0] < '0' || s[0] > '9' {
		return false
	}
	clean := strings.ReplaceAll(s, "_", "")
	if n, err := strconv.ParseInt(clean, 0, 64); err == nil {
		return n != 0
	}
	if f, err := strconv.ParseFloat(clean, 64); err == nil {
		return f != 0
	}
	return false
}

func findMultilineShellTrueCalls(text string) []multilineHit {
	tokens := tokenizePython(text)
	var hits []multilineHit
	for i := range tokens {
		openIdx, ok := isShellCallStart(tokens, i)
		if !ok {
			continue
		}
		depth := 1
		found := false
		scan := openIdx + 1
		for scan < len(tokens) && depth > 0 {
			cur := tokens[scan].text
			switch cur {
			case "(":
				depth++
			case ")":
				depth--
			case "shell":
				if depth == 1 && scan+2 < len(tokens) && tokens[scan+1].text == "=" && isTruthyShellValue(tokens[scan+2].text) {
					found = true
				}
			}
			scan++
		}
		if !found {
			continue
		}
		limit := min(scan, i+24)
		parts := make([]string, 0, limit-i)
		for k := i; k < limit; k++ {
			parts = append(parts, tokens[k].text)
		}
		hits = append(hits, multilineHit{line: tokens[i].line, snippet: strings.Join(parts, " ")})
	}
	return hits
}
