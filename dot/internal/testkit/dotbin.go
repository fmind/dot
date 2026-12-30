package testkit

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sync/singleflight"
)

type cachedDotBin struct {
	path string
	err  error
}

var (
	dotBinMu    sync.Mutex
	dotBinGroup singleflight.Group
	dotBinDir   string
	dotBinOnce  *cachedDotBin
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

// DotBinary compiles dot/cmd/dot once for the test binary using the real workstation environment.
// Call Cleanup from TestMain to remove the temporary directory when the test binary exits.
func DotBinary(tb testing.TB) string {
	tb.Helper()
	if prebuilt := prebuiltDotBinary(); prebuilt != "" {
		return prebuilt
	}
	root := RepoRoot(tb)
	env := RealHomeEnv(tb, "GOTOOLCHAIN=local")

	dotBinMu.Lock()
	cached := dotBinOnce
	dotBinMu.Unlock()
	if cached != nil {
		if cached.err != nil {
			tb.Fatalf("build dot binary: %v", cached.err)
		}
		return cached.path
	}
	v, _, _ := dotBinGroup.Do("dot", func() (any, error) {
		dotBinMu.Lock()
		if dotBinOnce != nil {
			existing := *dotBinOnce
			dotBinMu.Unlock()
			return existing, nil
		}
		dotBinMu.Unlock()
		built := buildDotBinary(root, env)
		dotBinMu.Lock()
		dotBinOnce = &built
		dotBinMu.Unlock()
		return built, nil
	})
	res, _ := v.(cachedDotBin)
	if res.err != nil {
		tb.Fatalf("build dot binary: %v", res.err)
	}
	return res.path
}

func buildDotBinary(root string, env []string) cachedDotBin {
	goBin, ok := NativeBinary("go")
	if !ok {
		return cachedDotBin{err: os.ErrNotExist}
	}
	dotBinMu.Lock()
	if dotBinDir == "" {
		dir, err := os.MkdirTemp("", "dot-test-bin-*")
		if err != nil {
			dotBinMu.Unlock()
			return cachedDotBin{err: err}
		}
		dotBinDir = dir
	}
	out := filepath.Join(dotBinDir, "dot")
	dotBinMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	cmd := exec.CommandContext(ctx, goBin, "-C", filepath.Join(root, "dot"), "build", "-o", out, "./cmd/dot")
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
	dotBinOnce = nil
	dotBinMu.Unlock()
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
}
