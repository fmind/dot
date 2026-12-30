package report

import "testing"

func TestUnicodeSafetyHelpers(t *testing.T) {
	t.Parallel()

	kindCases := []struct {
		r    rune
		want string
	}{
		{'a', ""},
		{' ', ""},
		{'\t', ""},
		{'\x1b', "ascii_control"},
		{'\u009b', "c1_control"},
		{'\u202e', "bidi_or_format"},
		{'\U000e0061', "unicode_tag"},
		{'\u3164', "invisible_filler"},
		{'\u00a0', "unsafe_whitespace"},
		{'\ufe0f', "variation_selector"},
	}
	for _, tc := range kindCases {
		if got := unsafeCharKind(tc.r); got != tc.want {
			t.Fatalf("unsafeCharKind(%U) = %q, want %q", tc.r, got, tc.want)
		}
	}

	if _, _, ok := FindUnsafeChar("safe \u2705\ufe0f text"); ok {
		t.Fatal("benign emoji VS16 should not be flagged as unsafe")
	}
	if r, kind, ok := FindUnsafeChar("bad \U000e0061 tag"); !ok || r != '\U000e0061' || kind != "unicode_tag" {
		t.Fatalf("FindUnsafeChar tag = (%U, %q, %v), want (U+E0061, unicode_tag, true)", r, kind, ok)
	}
	if got, want := SanitizeText("a\x1b[31m\r\n\u202e\U000e0061\u2705\ufe0f"), `a\u001b[31m\u000d\u000a\u202e\U000e0061`+"\u2705\ufe0f"; got != want {
		t.Fatalf("SanitizeText = %q, want %q", got, want)
	}
	if isBenignEmojiVS16([]rune{'\ufe0f'}, -1) || isBenignEmojiVS16([]rune{'\ufe0f'}, 1) {
		t.Fatal("out-of-bounds isBenignEmojiVS16 must return false")
	}
}

func BenchmarkSanitizeText(b *testing.B) {
	ascii := "dot_config/nvim/lua/config/autocmds.lua: clean status line with normal ASCII characters"
	mixed := "a\x1b[31m\r\n\u202e\U000e0061\u2705\ufe0f status message"
	b.Run("ascii", func(b *testing.B) {
		for b.Loop() {
			_ = SanitizeText(ascii)
		}
	})
	b.Run("mixed", func(b *testing.B) {
		for b.Loop() {
			_ = SanitizeText(mixed)
		}
	})
}
