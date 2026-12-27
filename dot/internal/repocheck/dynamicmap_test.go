package repocheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckDynamicMaps(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("good.go", `package p
type S struct {
	A map[string]any //allow:dynamic-map dynamic YAML frontmatter
	//allow:dynamic-map preserves unknown JSON keys
	B map[string]interface{}
}
// comment mentioning map[string]any must be ignored
func f() string { return "map[string]any" }
`)
	write("bad.go", `package p
var X map[string]any
var Y map[string]interface{}
//allow:dynamic-map
var Z map[string]any
`)
	write("bad_test.go", `package p
var TestMap map[string]any
`)
	write("tools/gen.go", `package tools
var ToolMap map[string]any
`)
	violations, err := CheckDynamicMaps(dir)
	if err != nil {
		t.Fatalf("CheckDynamicMaps: %v", err)
	}
	if len(violations) != 3 {
		t.Fatalf("expected 3 violations (bad.go lines 2,3,5), got %+v", violations)
	}
	if violations[0].Path != "bad.go" || violations[0].Line != 2 || violations[1].Line != 3 || violations[2].Line != 5 {
		t.Fatalf("unexpected violations: %+v", violations)
	}
	msg := formatDynamicMapDrift(violations)
	if !strings.Contains(msg, "3 unannotated") || !strings.Contains(msg, "bad.go:2") || !strings.Contains(msg, dynamicMapMarker) {
		t.Fatalf("unexpected drift message: %q", msg)
	}
}
