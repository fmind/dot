package report

import (
	"fmt"
	"strings"
	"unicode"
)

func isUnsafeRune(r rune) (string, bool) {
	if unicode.Is(unicode.Cc, r) && r != '\n' && r != '\r' && r != '\t' {
		return "control", true
	}
	if unicode.Is(unicode.Cf, r) {
		return "bidi_or_format", true
	}
	return "", false
}

func isSafeASCII(s string, allowNewlines bool) bool {
	for i := range len(s) {
		b := s[i]
		if b >= 0x7F {
			return false
		}
		if b < 0x20 && b != '\t' && (!allowNewlines || (b != '\n' && b != '\r')) {
			return false
		}
	}
	return true
}

// FindUnsafeChar returns the first control or bidi/format rune in text.
func FindUnsafeChar(text string) (r rune, kind string, ok bool) {
	if isSafeASCII(text, true) {
		return 0, "", false
	}
	for _, ch := range text {
		if k, bad := isUnsafeRune(ch); bad {
			return ch, k, true
		}
	}
	return 0, "", false
}

// HasASCIIControl reports whether s contains ASCII control characters (0x00-0x1F or 0x7F).
func HasASCIIControl(s string) bool {
	for i := range len(s) {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

// SanitizeText escapes control, CR/LF, and bidi/format runes for safe terminal display.
func SanitizeText(s string) string {
	if isSafeASCII(s, false) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		_, unsafe := isUnsafeRune(r)
		if unsafe || r == '\r' || r == '\n' {
			if r > 0xFFFF {
				fmt.Fprintf(&b, `\U%08x`, r)
			} else {
				fmt.Fprintf(&b, `\u%04x`, r)
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
