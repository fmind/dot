package report

import (
	"fmt"
	"strings"
	"unicode"
)

var (
	benignNonSoEmojiBases = map[rune]bool{
		0x203C: true, 0x2049: true, 0x2139: true, 0x2194: true, 0x2195: true,
		0x21A9: true, 0x21AA: true, 0x2934: true, 0x2935: true, 0x3030: true, 0x303D: true,
	}
	invisibleFillers = map[rune]bool{
		0x034F: true, 0x115F: true, 0x1160: true, 0x17B4: true, 0x17B5: true,
		0x180B: true, 0x180C: true, 0x180D: true, 0x180E: true, 0x180F: true,
		0x2800: true, 0x3164: true, 0xFFA0: true,
	}
)

func isVariationSelector(r rune) bool {
	return (r >= 0xFE00 && r <= 0xFE0F) || (r >= 0xE0100 && r <= 0xE01EF)
}

func isUnicodeTag(r rune) bool {
	return r >= 0xE0000 && r <= 0xE007F
}

func isBenignEmojiVS16(runes []rune, idx int) bool {
	if idx < 1 || idx >= len(runes) {
		return false
	}
	if runes[idx] != 0xFE0F {
		return false
	}
	prev := runes[idx-1]
	isKeycap := prev == '#' || prev == '*' || (prev >= '0' && prev <= '9')
	isBase := !invisibleFillers[prev] && (unicode.Is(unicode.So, prev) || isKeycap || benignNonSoEmojiBases[prev])
	if !isBase {
		return false
	}
	rest := runes[idx+1:]
	if len(rest) == 0 {
		return true
	}
	return !isVariationSelector(rest[0])
}

func unsafeCharKind(r rune) string {
	if unicode.Is(unicode.Cc, r) && r != '\n' && r != '\r' && r != '\t' {
		if r < 128 {
			return "ascii_control"
		}
		return "c1_control"
	}
	if isUnicodeTag(r) {
		return "unicode_tag"
	}
	if invisibleFillers[r] {
		return "invisible_filler"
	}
	if unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r) || (unicode.Is(unicode.Zs, r) && r != ' ') {
		return "unsafe_whitespace"
	}
	if isVariationSelector(r) {
		return "variation_selector"
	}
	if unicode.Is(unicode.Cf, r) {
		return "bidi_or_format"
	}
	return ""
}

func isSafeASCII(s string) bool {
	for i := range len(s) {
		b := s[i]
		if b >= 0x7F || (b < 0x20 && b != '\t' && b != '\n' && b != '\r') {
			return false
		}
	}
	return true
}

func isSafeSanitizeASCII(s string) bool {
	for i := range len(s) {
		b := s[i]
		if b >= 0x7F || (b < 0x20 && b != '\t') {
			return false
		}
	}
	return true
}

// FindUnsafeChar returns the first unsafe rune in text, skipping benign emoji VS16 selectors.
func FindUnsafeChar(text string) (r rune, kind string, ok bool) {
	if isSafeASCII(text) {
		return 0, "", false
	}
	runes := []rune(text)
	for idx, ch := range runes {
		k := unsafeCharKind(ch)
		if k == "" || isBenignEmojiVS16(runes, idx) {
			continue
		}
		return ch, k, true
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

// SanitizeText escapes control, ANSI/ESC, CR/LF, bidi, tag, invisible, and unsafe-whitespace runes for safe terminal display.
func SanitizeText(s string) string {
	if isSafeSanitizeASCII(s) {
		return s
	}
	runes := []rune(s)
	var b strings.Builder
	b.Grow(len(s))
	for idx, r := range runes {
		if (unsafeCharKind(r) != "" && !isBenignEmojiVS16(runes, idx)) || r == '\r' || r == '\n' {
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
