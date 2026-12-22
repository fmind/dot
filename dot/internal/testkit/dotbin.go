package testkit

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

var (
	dotBinOnce sync.Once
	dotBinDir  string
	dotBinPath string
	errDotBin  error
)

// DotBinary compiles dot/cmd/dot once per test binary using the real workstation environment.
// Call Cleanup from TestMain to remove the temporary directory when the test binary exits.
func DotBinary(tb testing.TB) string {
	tb.Helper()
	root := RepoRoot(tb)
	env := RealHomeEnv(tb, "GOTOOLCHAIN=local")
	dotBinOnce.Do(func() {
		goBin, ok := NativeBinary("go")
		if !ok {
			errDotBin = os.ErrNotExist
			return
		}
		//nolint:usetesting // Shared across all parallel tests via sync.Once; cleaned up by Cleanup() in TestMain.
		dir, err := os.MkdirTemp("", "dot-test-bin-*")
		if err != nil {
			errDotBin = err
			return
		}
		dotBinDir = dir
		out := filepath.Join(dir, "dot")
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		//nolint:gosec // G204: compiles this repository's dot/cmd/dot binary once for integration tests.
		cmd := exec.CommandContext(ctx, goBin, "-C", filepath.Join(root, "dot"), "build", "-o", out, "./cmd/dot")
		cmd.Env = env
		var output bytes.Buffer
		cmd.Stdout = &output
		cmd.Stderr = &output
		if err := cmd.Run(); err != nil {
			errDotBin = &buildError{msg: output.String(), err: err}
			return
		}
		dotBinPath = out
	})
	if errDotBin != nil {
		tb.Fatalf("build dot binary: %v", errDotBin)
	}
	return dotBinPath
}

type buildError struct {
	msg string
	err error
}

func (e *buildError) Error() string {
	return e.err.Error() + "\n" + e.msg
}

// Cleanup removes shared temporary artifacts created during the test binary lifetime.
func Cleanup() {
	if dotBinDir != "" {
		_ = os.RemoveAll(dotBinDir)
	}
}
