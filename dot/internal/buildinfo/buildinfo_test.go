package buildinfo_test

import (
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/buildinfo"
	"github.com/fmind/dot/dot/internal/testkit"
)

//nolint:paralleltest // mutates buildinfo.Version to test EffectiveVersion branches
func TestEffectiveVersionAndVersionTarget(t *testing.T) {
	if os.Getenv("DOT_BUILDINFO_VERSION_PROBE") == "1" {
		t.Log("dot version " + buildinfo.EffectiveVersion())
		return
	}

	fnName := runtime.FuncForPC(reflect.ValueOf(buildinfo.EffectiveVersion).Pointer()).Name()
	versionTarget := strings.TrimSuffix(fnName, ".EffectiveVersion") + ".Version"
	if got := buildinfo.EffectiveVersion(); got == "" {
		t.Fatal("EffectiveVersion() returned empty string")
	}
	if !strings.HasSuffix(versionTarget, "/internal/buildinfo.Version") || strings.HasPrefix(versionTarget, ".") {
		t.Fatalf("unexpected versionTarget %q", versionTarget)
	}
	if buildinfo.ValidVersion("bad ver") {
		t.Fatal("ValidVersion accepted invalid version")
	}
	if !buildinfo.ValidVersion("1.2.3") {
		t.Fatal("ValidVersion rejected valid version")
	}
	wantFlags := "-s -w -X " + versionTarget + "=1.2.3"

	origVer := buildinfo.Version
	t.Cleanup(func() { buildinfo.Version = origVer })
	buildinfo.Version = "v9.9.9"
	if got := buildinfo.EffectiveVersion(); got != "9.9.9" {
		t.Fatalf("EffectiveVersion(version) = %q, want 9.9.9", got)
	}
	buildinfo.Version = ""
	if got := buildinfo.EffectiveVersion(); got != "dev" {
		t.Fatalf("EffectiveVersion(empty) = %q, want dev", got)
	}
	buildinfo.Version = origVer

	testkit.AcquireHeavy(t)
	cmd := exec.CommandContext(
		t.Context(),
		"go", "test", "-v", "-count=1", "-trimpath", "-ldflags", wantFlags,
		"-run", "^TestEffectiveVersionAndVersionTarget$", ".",
	)
	cmd.Env = append(testkit.RealHomeEnv(t), "DOT_BUILDINFO_VERSION_PROBE=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go test versioned probe failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "dot version 1.2.3") {
		t.Fatalf("probe output missing expected version:\n%s", out)
	}
}
