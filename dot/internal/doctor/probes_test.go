package doctor

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckBinaryFreshnessUnstampedAndMissingVersion(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "go.mod"), []byte("module example.com/fake\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "main.go"), []byte("package main\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	unstamped := filepath.Join(tmp, "dot-unstamped")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", unstamped, ".")
	cmd.Dir = srcDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build unstamped failed: %v\n%s", err, out)
	}
	got := checkBinaryFreshness("dot", unstamped, srcDir, "19.0.0", "abc")
	if got.Status != "fail" || got.Condition != "stale" {
		t.Fatalf("unstamped binary = %+v, want fail/stale", got)
	}

	digest := strings.Repeat("a", 64)
	stamped := filepath.Join(tmp, "dot-stamped")
	cmd = exec.CommandContext(
		t.Context(),
		"go", "build",
		"-ldflags", "-X github.com/fmind/dot/dot/internal/buildinfo.Stamp=dot-buildinfo/v1:19.0.0:"+digest+";",
		"-o", stamped, ".",
	)
	cmd.Dir = srcDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build stamped failed: %v\n%s", err, out)
	}
	// Fake binary lacks buildinfo import, so test missing VERSION via unstamped check vs empty sourceVersion.
	if got := checkBinaryFreshness("dot", filepath.Join(tmp, "missing"), srcDir, "", digest); got.Status != "fail" || got.Condition != "stale" {
		t.Fatalf("missing binary = %+v, want fail/stale", got)
	}

	realDot := filepath.Join(tmp, "dot-real")
	cmd = exec.CommandContext(
		t.Context(),
		"go", "build",
		"-ldflags", "-X github.com/fmind/dot/dot/internal/buildinfo.Stamp=dot-buildinfo/v1:19.0.0:"+digest+";",
		"-o", realDot, "./cmd/dot",
	)
	cmd.Dir = filepath.Join("..", "..")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build real dot failed: %v\n%s", err, out)
	}
	if got := checkBinaryFreshness("dot", realDot, srcDir, "", digest); got.Status != "fail" || got.Condition != "broken" {
		t.Fatalf("empty source VERSION = %+v, want fail/broken", got)
	}
}
