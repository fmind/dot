package miseutil_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fmind/dot/dot/internal/miseutil"
)

func TestMiseutilPathsAndPins(t *testing.T) {
	t.Parallel()
	if got := miseutil.DataDir("/h", func(k string) string {
		if k == "MISE_DATA_DIR" {
			return "/custom/mise/"
		}
		return ""
	}); got != "/custom/mise" {
		t.Fatalf("DataDir = %q, want /custom/mise", got)
	}
	if got := miseutil.ShimsDir("/h", func(string) string { return "" }); got != "/h/.local/share/mise/shims" {
		t.Fatalf("ShimsDir = %q", got)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mise.toml"), []byte("min_version = \"2026.12.12\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lock := `
[[tools.go]]
version = "1.27.5"

[[tools.python]]
version = "3.15.2"

[[tools.fish]]
version = "4.0.0"
`
	if err := os.WriteFile(filepath.Join(dir, "mise.lock"), []byte(lock), 0o600); err != nil {
		t.Fatal(err)
	}
	pins, err := miseutil.LoadCanonicalPins(dir)
	if err != nil {
		t.Fatalf("LoadCanonicalPins failed: %v", err)
	}
	if pins.MinMiseVersion != "2026.12.12" || pins.CanonicalGoMinor != "1.27" || pins.CanonicalPythonMinor != "3.15" {
		t.Fatalf("unexpected pins: %+v", pins)
	}
	if _, hasFish := pins.Tools["fish"]; hasFish {
		t.Fatalf("workstation-only fish should be excluded: %+v", pins.Tools)
	}
}
