package buildinfo_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/buildinfo"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestReadBinaryMetaReadsVCSAndHandlesNonGo(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	nonGo := filepath.Join(tmp, "script.sh")
	if err := os.WriteFile(nonGo, []byte("#!/bin/sh\necho hi\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	meta, err := buildinfo.ReadBinaryMeta(nonGo)
	if err != nil || meta.IsGoBinary {
		t.Fatalf("non-Go binary = (%+v, %v), want (IsGoBinary:false, nil)", meta, err)
	}

	modDir := filepath.Join(tmp, "mod")
	if err := os.MkdirAll(modDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte("module example.com/probe\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte("package main\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = modDir
		cmd.Env = testkit.CleanGitEnv(tmp, "")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-b", "main")
	runGit("-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "add", ".")
	runGit("-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "-m", "init")
	revCmd := exec.CommandContext(t.Context(), "git", "rev-parse", "HEAD")
	revCmd.Dir = modDir
	revCmd.Env = testkit.CleanGitEnv(tmp, "")
	revOut, err := revCmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	wantRev := strings.TrimSpace(string(revOut))

	testkit.AcquireHeavy(t)
	cleanBin := filepath.Join(tmp, "probe-clean")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-ldflags", "-s -w", "-o", cleanBin, ".")
	cmd.Dir = modDir
	cmd.Env = testkit.RealHomeEnv(t)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build clean failed: %v\n%s", err, out)
	}
	cleanMeta, err := buildinfo.ReadBinaryMeta(cleanBin)
	if err != nil {
		t.Fatalf("ReadBinaryMeta(clean): %v", err)
	}
	if !cleanMeta.IsGoBinary || cleanMeta.VCSRevision != wantRev || cleanMeta.VCSModified {
		t.Fatalf("ReadBinaryMeta(clean) = %+v, want rev=%s modified=false", cleanMeta, wantRev)
	}

	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte("package main\nfunc main() { println(1) }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dirtyBin := filepath.Join(tmp, "probe-dirty")
	dcmd := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-ldflags", "-s -w", "-o", dirtyBin, ".")
	dcmd.Dir = modDir
	dcmd.Env = testkit.RealHomeEnv(t)
	if out, err := dcmd.CombinedOutput(); err != nil {
		t.Fatalf("go build dirty failed: %v\n%s", err, out)
	}
	dirtyMeta, err := buildinfo.ReadBinaryMeta(dirtyBin)
	if err != nil {
		t.Fatalf("ReadBinaryMeta(dirty): %v", err)
	}
	if !dirtyMeta.IsGoBinary || dirtyMeta.VCSRevision != wantRev || !dirtyMeta.VCSModified {
		t.Fatalf("ReadBinaryMeta(dirty) = %+v, want rev=%s modified=true", dirtyMeta, wantRev)
	}
}

//nolint:paralleltest // mutates buildinfo.Version to test EffectiveVersion branches
func TestEffectiveVersionAndVersionTarget(t *testing.T) {
	if os.Getenv("DOT_BUILDINFO_VERSION_PROBE") == "1" {
		t.Log("dot version " + buildinfo.EffectiveVersion())
		return
	}

	versionTarget := reflect.TypeFor[buildinfo.BinaryMeta]().PkgPath() + ".Version"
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
