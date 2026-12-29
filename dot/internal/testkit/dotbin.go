package testkit

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type cachedDotBin struct {
	path string
	err  error
}

var (
	dotBinMu      sync.Mutex
	dotBinDir     string
	dotBinByCover = map[bool]cachedDotBin{}
	dotBinSeq     int
)

func prebuiltDotBinary() string {
	prebuilt := strings.TrimSpace(os.Getenv("DOT_TEST_BINARY"))
	if prebuilt == "" {
		return ""
	}
	abs, err := filepath.Abs(prebuilt)
	if err != nil {
		return ""
	}
	rootFS, err := os.OpenRoot(filepath.Dir(abs))
	if err != nil {
		return ""
	}
	defer func() { _ = rootFS.Close() }()
	info, err := rootFS.Stat(filepath.Base(abs))
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return abs
}

// DotBinary compiles dot/cmd/dot once per coverage mode for the test binary using the real workstation environment.
// Call Cleanup from TestMain to remove the temporary directory when the test binary exits.
func DotBinary(tb testing.TB) string {
	tb.Helper()
	if prebuilt := prebuiltDotBinary(); prebuilt != "" {
		return prebuilt
	}
	root := RepoRoot(tb)
	env := RealHomeEnv(tb, "GOTOOLCHAIN=local")
	cover := strings.TrimSpace(os.Getenv("DOT_TEST_GOCOVERDIR")) != ""

	dotBinMu.Lock()
	if cached, ok := dotBinByCover[cover]; ok {
		dotBinMu.Unlock()
		if cached.err != nil {
			tb.Fatalf("build dot binary: %v", cached.err)
		}
		return cached.path
	}
	cached := buildDotBinary(root, env, cover)
	dotBinByCover[cover] = cached
	dotBinMu.Unlock()

	if cached.err != nil {
		tb.Fatalf("build dot binary: %v", cached.err)
	}
	return cached.path
}

func buildDotBinary(root string, env []string, cover bool) cachedDotBin {
	goBin, ok := NativeBinary("go")
	if !ok {
		return cachedDotBin{err: os.ErrNotExist}
	}
	if dotBinDir == "" {
		dir, err := os.MkdirTemp("", "dot-test-bin-*")
		if err != nil {
			return cachedDotBin{err: err}
		}
		dotBinDir = dir
	}
	dotBinSeq++
	subDir := filepath.Join(dotBinDir, strconv.Itoa(dotBinSeq))
	if err := os.MkdirAll(subDir, 0o750); err != nil {
		return cachedDotBin{err: err}
	}
	out := filepath.Join(subDir, "dot")
	args := []string{"-C", filepath.Join(root, "dot"), "build"}
	if cover {
		args = append(args, "-cover", "-covermode=atomic", "-coverpkg=./cmd/...,./internal/...")
	}
	args = append(args, "-o", out, "./cmd/dot")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	//nolint:gosec // G204: compiles this repository's dot/cmd/dot binary once for integration tests.
	cmd := exec.CommandContext(ctx, goBin, args...)
	cmd.Env = EnvWith(env, "CGO_ENABLED=0")
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Run(); err != nil {
		return cachedDotBin{err: &buildError{msg: output.String(), err: err}}
	}
	return cachedDotBin{path: out}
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
	dotBinMu.Lock()
	dir := dotBinDir
	dotBinDir = ""
	clear(dotBinByCover)
	dotBinMu.Unlock()
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
}
