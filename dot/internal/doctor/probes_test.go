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
	otherDigest := strings.Repeat("b", 64)
	buildDot := func(name, stamp string) string {
		t.Helper()
		bin := filepath.Join(tmp, name)
		cmd := exec.CommandContext(
			t.Context(),
			"go", "build",
			"-ldflags", "-X github.com/fmind/dot/dot/internal/buildinfo.Stamp="+stamp,
			"-o", bin, "./cmd/dot",
		)
		cmd.Dir = filepath.Join("..", "..")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build %s failed: %v\n%s", name, err, out)
		}
		return bin
	}

	realDot := buildDot("dot-real", "dot-buildinfo/v1:19.0.0:"+digest+";")
	releaseDot := buildDot("dot-release", "dot-buildinfo/v1:19.0.0:;")
	shallowDot := buildDot("dot-shallow", "dot-buildinfo/v1:dev:"+digest+";")
	shallowNoDigest := buildDot("dot-shallow-nodig", "dot-buildinfo/v1:dev:;")

	cases := []struct {
		name      string
		bin       string
		sourceVer string
		sourceDig string
		wantStat  string
		wantCond  string
	}{
		{name: "missing binary", bin: filepath.Join(tmp, "missing"), sourceVer: "", sourceDig: digest, wantStat: "fail", wantCond: "stale"},
		{name: "missing source version and digest", bin: realDot, sourceVer: "", sourceDig: "", wantStat: "fail", wantCond: "broken"},
		{name: "matching version and digest", bin: realDot, sourceVer: "19.0.0", sourceDig: digest, wantStat: "pass", wantCond: "healthy"},
		{name: "mismatched digest", bin: realDot, sourceVer: "19.0.0", sourceDig: otherDigest, wantStat: "fail", wantCond: "stale"},
		{name: "matching digest with mismatched version", bin: realDot, sourceVer: "19.1.0", sourceDig: digest, wantStat: "fail", wantCond: "stale"},
		{name: "release binary matching tag", bin: releaseDot, sourceVer: "19.0.0", sourceDig: digest, wantStat: "pass", wantCond: "healthy"},
		{name: "release binary mismatched tag", bin: releaseDot, sourceVer: "19.1.0", sourceDig: digest, wantStat: "fail", wantCond: "stale"},
		{name: "release binary missing tag", bin: releaseDot, sourceVer: "", sourceDig: digest, wantStat: "fail", wantCond: "broken"},
		{name: "shallow dev stamp matching digest", bin: shallowDot, sourceVer: "", sourceDig: digest, wantStat: "pass", wantCond: "healthy"},
		{name: "shallow dev stamp mismatched digest", bin: shallowDot, sourceVer: "", sourceDig: otherDigest, wantStat: "fail", wantCond: "stale"},
		{name: "dev stamp without digest", bin: shallowNoDigest, sourceVer: "19.0.0", sourceDig: digest, wantStat: "fail", wantCond: "stale"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := checkBinaryFreshness("dot", tc.bin, srcDir, tc.sourceVer, tc.sourceDig)
			if got.Status != tc.wantStat || got.Condition != tc.wantCond {
				t.Fatalf("checkBinaryFreshness(%s) = %+v, want %s/%s", tc.name, got, tc.wantStat, tc.wantCond)
			}
		})
	}
}
