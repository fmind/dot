package gws

import "testing"

func TestIsTOML(t *testing.T) {
	t.Parallel()
	for _, yes := range []string{"mise.toml", ".mise.toml", "config.toml"} {
		if !isTOML(yes) {
			t.Errorf("isTOML(%q) = false, want true", yes)
		}
	}
	for _, no := range []string{"mise.lock", "config.json", "notes.md", "config.TOML"} {
		if isTOML(no) {
			t.Errorf("isTOML(%q) = true, want false", no)
		}
	}
}
