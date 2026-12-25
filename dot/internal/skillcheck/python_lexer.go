package skillcheck

import "unicode"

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
