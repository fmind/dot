package trust

import "testing"

func TestAuditStatusStyle(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"ok":        "pass",
		"forbidden": "fail",
		"missing":   "warn",
		"stale":     "warn",
		"temp":      "warn",
		"unknown":   "warn",
	}
	for status, want := range cases {
		if got := auditStatusStyle(status); got != want {
			t.Errorf("auditStatusStyle(%q) = %q, want %q", status, got, want)
		}
	}
}
