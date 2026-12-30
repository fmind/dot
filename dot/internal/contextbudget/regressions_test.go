package contextbudget

import "testing"

func TestCapitalize(t *testing.T) {
	t.Parallel()
	if got := capitalize("global"); got != "Global" {
		t.Fatalf("capitalize(global) = %q, want Global", got)
	}
	if got := capitalize(""); got != "" {
		t.Fatalf("capitalize empty = %q, want empty", got)
	}
}
