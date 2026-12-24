package htmlbundle

import (
	"strings"
	"unicode/utf8"
)

type cssTokenType uint8

const (
	cssEOF cssTokenType = iota
	cssComment
	cssWhitespace
	cssString
	cssBadString
	cssAtKeyword
	cssURL
	cssBadURL
	cssFunction
	cssLParen
	cssRParen
	cssSemicolon
	cssRBrace
	cssOther
)

// cssLexer tokenizes preprocessed CSS per W3C CSS Syntax Module Level 3 §4.3.
type cssLexer struct {
	src      string
	pos      int
	hasPeek  bool
	peekType cssTokenType
	peekRaw  string
}

func (s *cssLexer) unread(tt cssTokenType, raw string) {
	s.hasPeek = true
	s.peekType = tt
	s.peekRaw = raw
}

func newCSSLexer(raw string) *cssLexer {
	return &cssLexer{src: cssNormLines.Replace(raw)}
}

func isCSSWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n'
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func isASCIIHexDigit(b byte) bool {
	return isASCIIDigit(b) || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func isCSSNonPrintable(b byte) bool {
	return b <= 0x08 || b == 0x0b || (b >= 0x0e && b <= 0x1f) || b == 0x7f
}

func isCSSIdentStartAt(src string, pos int) bool {
	if pos >= len(src) {
		return false
	}
	b := src[pos]
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || b == '_' || b >= 0x80
}

func isCSSIdentCodePointAt(src string, pos int) bool {
	if pos >= len(src) {
		return false
	}
	b := src[pos]
	return isCSSIdentStartAt(src, pos) || isASCIIDigit(b) || b == '-'
}

func (s *cssLexer) isValidEscapeAt(pos int) bool {
	return pos+1 < len(s.src) && s.src[pos] == '\\' && s.src[pos+1] != '\n'
}

func (s *cssLexer) startsIdentAt(pos int) bool {
	if pos >= len(s.src) {
		return false
	}
	if s.src[pos] == '-' {
		return pos+1 < len(s.src) && (s.src[pos+1] == '-' || isCSSIdentStartAt(s.src, pos+1) || s.isValidEscapeAt(pos+1))
	}
	return isCSSIdentStartAt(s.src, pos) || s.isValidEscapeAt(pos)
}

func (s *cssLexer) startsNumberAt(pos int) bool {
	if pos >= len(s.src) {
		return false
	}
	c := s.src[pos]
	if c == '+' || c == '-' {
		pos++
		if pos >= len(s.src) {
			return false
		}
		c = s.src[pos]
	}
	if c == '.' {
		return pos+1 < len(s.src) && isASCIIDigit(s.src[pos+1])
	}
	return isASCIIDigit(c)
}

func (s *cssLexer) consumeEscapeRune() rune {
	s.pos++
	if s.pos >= len(s.src) {
		return '\ufffd'
	}
	if isASCIIHexDigit(s.src[s.pos]) {
		hexStart := s.pos
		for s.pos < len(s.src) && s.pos-hexStart < 6 && isASCIIHexDigit(s.src[s.pos]) {
			s.pos++
		}
		r := decodeCSSCodePoint(s.src[hexStart:s.pos])
		if s.pos < len(s.src) && isCSSWhitespace(s.src[s.pos]) {
			s.pos++
		}
		return r
	}
	r, size := utf8.DecodeRuneInString(s.src[s.pos:])
	s.pos += max(size, 1)
	return r
}

func (s *cssLexer) advanceEscape() {
	_ = s.consumeEscapeRune()
}

func (s *cssLexer) skipWhitespace() {
	for s.pos < len(s.src) && isCSSWhitespace(s.src[s.pos]) {
		s.pos++
	}
}

func (s *cssLexer) skipDigits() {
	for s.pos < len(s.src) && isASCIIDigit(s.src[s.pos]) {
		s.pos++
	}
}

func (s *cssLexer) consumeIdent() {
	for s.pos < len(s.src) {
		if isCSSIdentCodePointAt(s.src, s.pos) {
			s.pos++
			continue
		}
		if s.isValidEscapeAt(s.pos) {
			s.advanceEscape()
			continue
		}
		break
	}
}

func (s *cssLexer) consumeComment() (cssTokenType, string) {
	start := s.pos
	if end := strings.Index(s.src[s.pos+2:], "*/"); end >= 0 {
		s.pos += 2 + end + 2
	} else {
		s.pos = len(s.src)
	}
	return cssComment, s.src[start:s.pos]
}

func (s *cssLexer) consumeString(quote byte) (cssTokenType, string) {
	start := s.pos
	s.pos++
	for s.pos < len(s.src) {
		c := s.src[s.pos]
		switch c {
		case quote:
			s.pos++
			return cssString, s.src[start:s.pos]
		case '\n':
			return cssBadString, s.src[start:s.pos]
		case '\\':
			if s.pos+1 >= len(s.src) {
				s.pos++
				return cssString, s.src[start:s.pos]
			}
			if s.src[s.pos+1] == '\n' {
				s.pos += 2
				continue
			}
			s.advanceEscape()
		default:
			s.pos++
		}
	}
	return cssString, s.src[start:s.pos]
}

func (s *cssLexer) consumeNumber() (cssTokenType, string) {
	start := s.pos
	if s.src[s.pos] == '+' || s.src[s.pos] == '-' {
		s.pos++
	}
	s.skipDigits()
	if s.pos+1 < len(s.src) && s.src[s.pos] == '.' && isASCIIDigit(s.src[s.pos+1]) {
		s.pos += 2
		s.skipDigits()
	}
	if s.pos < len(s.src) && (s.src[s.pos] == 'e' || s.src[s.pos] == 'E') {
		exp := s.pos + 1
		if exp < len(s.src) && (s.src[exp] == '+' || s.src[exp] == '-') {
			exp++
		}
		if exp < len(s.src) && isASCIIDigit(s.src[exp]) {
			s.pos = exp
			s.skipDigits()
		}
	}
	if s.startsIdentAt(s.pos) {
		s.consumeIdent()
	} else if s.pos < len(s.src) && s.src[s.pos] == '%' {
		s.pos++
	}
	return cssOther, s.src[start:s.pos]
}

func (s *cssLexer) consumeBadURLRemnants() {
	for s.pos < len(s.src) {
		if s.src[s.pos] == ')' {
			s.pos++
			return
		}
		if s.isValidEscapeAt(s.pos) {
			s.advanceEscape()
			continue
		}
		s.pos++
	}
}

func (s *cssLexer) consumeURLBody(start int) (cssTokenType, string) {
	s.skipWhitespace()
	for s.pos < len(s.src) {
		c := s.src[s.pos]
		if c == ')' {
			s.pos++
			return cssURL, s.src[start:s.pos]
		}
		if isCSSWhitespace(c) {
			s.skipWhitespace()
			if s.pos >= len(s.src) {
				return cssURL, s.src[start:s.pos]
			}
			if s.src[s.pos] == ')' {
				s.pos++
				return cssURL, s.src[start:s.pos]
			}
			s.consumeBadURLRemnants()
			return cssBadURL, s.src[start:s.pos]
		}
		if c == '"' || c == '\'' || c == '(' || isCSSNonPrintable(c) {
			s.consumeBadURLRemnants()
			return cssBadURL, s.src[start:s.pos]
		}
		if c == '\\' {
			if s.isValidEscapeAt(s.pos) {
				s.advanceEscape()
				continue
			}
			s.consumeBadURLRemnants()
			return cssBadURL, s.src[start:s.pos]
		}
		s.pos++
	}
	return cssURL, s.src[start:s.pos]
}

func (s *cssLexer) consumeIdentLike() (cssTokenType, string) {
	start := s.pos
	s.consumeIdent()
	if s.pos >= len(s.src) || s.src[s.pos] != '(' {
		return cssOther, s.src[start:s.pos]
	}
	rawName := s.src[start:s.pos]
	s.pos++
	isURL := strings.EqualFold(rawName, "url")
	if !isURL && strings.ContainsRune(rawName, '\\') {
		isURL = strings.ToLower(unescapeCSS(rawName)) == "url"
	}
	if !isURL {
		return cssFunction, s.src[start:s.pos]
	}
	peek := s.pos
	for peek < len(s.src) && isCSSWhitespace(s.src[peek]) {
		peek++
	}
	if peek < len(s.src) && (s.src[peek] == '"' || s.src[peek] == '\'') {
		return cssFunction, s.src[start:s.pos]
	}
	return s.consumeURLBody(start)
}

func (s *cssLexer) next() (cssTokenType, string) {
	if s.hasPeek {
		s.hasPeek = false
		return s.peekType, s.peekRaw
	}
	if s.pos >= len(s.src) {
		return cssEOF, ""
	}
	start := s.pos
	c := s.src[s.pos]
	if c == '/' && s.pos+1 < len(s.src) && s.src[s.pos+1] == '*' {
		return s.consumeComment()
	}
	if isCSSWhitespace(c) {
		s.skipWhitespace()
		return cssWhitespace, s.src[start:s.pos]
	}
	switch c {
	case '"', '\'':
		return s.consumeString(c)
	case '(':
		s.pos++
		return cssLParen, "("
	case ')':
		s.pos++
		return cssRParen, ")"
	case ';':
		s.pos++
		return cssSemicolon, ";"
	case '}':
		s.pos++
		return cssRBrace, "}"
	case '@':
		s.pos++
		if s.startsIdentAt(s.pos) {
			s.consumeIdent()
			return cssAtKeyword, s.src[start:s.pos]
		}
		return cssOther, "@"
	case '<':
		if strings.HasPrefix(s.src[s.pos:], "<!--") {
			s.pos += 4
			return cssOther, "<!--"
		}
	case '-':
		if strings.HasPrefix(s.src[s.pos:], "-->") {
			s.pos += 3
			return cssOther, "-->"
		}
	case '#':
		s.pos++
		if s.pos < len(s.src) && (isCSSIdentCodePointAt(s.src, s.pos) || s.isValidEscapeAt(s.pos)) {
			s.consumeIdent()
		}
		return cssOther, s.src[start:s.pos]
	}
	if s.startsNumberAt(s.pos) {
		return s.consumeNumber()
	}
	if s.startsIdentAt(s.pos) {
		return s.consumeIdentLike()
	}
	_, size := utf8.DecodeRuneInString(s.src[s.pos:])
	s.pos += max(size, 1)
	return cssOther, s.src[start:s.pos]
}
