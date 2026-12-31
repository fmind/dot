package report

import "testing"

func TestSanitizeAndUnsafeCharHelpers(t *testing.T) {
	t.Parallel()

	if _, _, ok := FindUnsafeChar("clean text\twith\nnewlines"); ok {
		t.Fatal("clean text should not be flagged as unsafe")
	}
	if r, kind, ok := FindUnsafeChar("bad \x1b esc"); !ok || r != '\x1b' || kind != "control" {
		t.Fatalf("FindUnsafeChar esc = (%U, %q, %v), want (U+001B, control, true)", r, kind, ok)
	}
	if r, kind, ok := FindUnsafeChar("bad \u202e bidi"); !ok || r != '\u202e' || kind != "bidi_or_format" {
		t.Fatalf("FindUnsafeChar bidi = (%U, %q, %v), want (U+202E, bidi_or_format, true)", r, kind, ok)
	}
	if got, want := SanitizeText("a\x1b[31m\r\n\u202e\U000e0061"), `a\u001b[31m\u000d\u000a\u202e\U000e0061`; got != want {
		t.Fatalf("SanitizeText = %q, want %q", got, want)
	}
	if !HasASCIIControl("a\nb") || HasASCIIControl("plain") {
		t.Fatal("HasASCIIControl mismatch")
	}
}
