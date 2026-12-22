package trust

import (
	"strings"
	"testing"
)

func TestFullMatch(t *testing.T) {
	t.Parallel()

	cases := []struct {
		target  string
		pattern string
		want    bool
	}{
		{"a/b/c", "a/b/c", true},
		{"/a/b/c/", "a/b/c", true},
		{"a/b/c", "**/c", true},
		{"c", "**/c", true},
		{"a/b/c/d", "a/**/d", true},
		{"a/d", "a/**/d", true},
		{"a/b/c", "a/*/c", true},
		{"a/b/c", "a/*", false},
		{"a/b/c", "a/[bad", false},
		{"a/b/c", "x/**", false},
		{"", "", true},
		{"a", "", false},
	}
	for _, tc := range cases {
		if got := fullMatch(tc.target, tc.pattern); got != tc.want {
			t.Fatalf("fullMatch(%q, %q) = %v, want %v", tc.target, tc.pattern, got, tc.want)
		}
	}

	// Adversarial multi-** pattern must complete quickly (polynomial, not exponential).
	target := strings.Repeat("a/", 30) + "b"
	pattern := strings.Repeat("**/a/", 12) + "c"
	if fullMatch(target, pattern) {
		t.Fatal("expected multi-** non-match")
	}
}

func FuzzFullMatch(f *testing.F) {
	f.Add("a/b/c", "a/**/c")
	f.Add(strings.Repeat("a/", 20)+"b", strings.Repeat("**/", 10)+"c")
	f.Fuzz(func(_ *testing.T, target, pattern string) {
		if len(target) > 256 || len(pattern) > 256 {
			return
		}
		_ = fullMatch(target, pattern)
	})
}
