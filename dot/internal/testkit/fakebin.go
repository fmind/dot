package testkit

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// execForkMu serializes executable stub creation against testkit subprocess forks so parallel
// tests on Linux cannot inherit an open write FD and trigger transient ETXTBSY (go.dev/issue/22315).
var execForkMu sync.RWMutex

// WriteExecutable creates parent directories and writes an executable file with the requested mode.
func WriteExecutable(tb testing.TB, path, content string, mode os.FileMode) string {
	tb.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		tb.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	execForkMu.Lock()
	defer execForkMu.Unlock()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		tb.Fatalf("write %s: %v", path, err)
	}
	if err := os.Chmod(path, mode); err != nil {
		tb.Fatalf("chmod %s: %v", path, err)
	}
	return path
}
