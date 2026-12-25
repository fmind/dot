package testkit

import (
	"os"
	"path/filepath"
	"testing"
)

// WriteExecutable creates parent directories and writes an executable file with the requested mode.
func WriteExecutable(tb testing.TB, path, content string, mode os.FileMode) string {
	tb.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // G301: temp test bin dir.
		tb.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		tb.Fatalf("write %s: %v", path, err)
	}
	if err := os.Chmod(path, mode); err != nil {
		tb.Fatalf("chmod %s: %v", path, err)
	}
	return path
}
