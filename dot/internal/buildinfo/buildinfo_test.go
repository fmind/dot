package buildinfo_test

import (
	"os"
	"os/exec"
	"path/filepath"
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
func TestEffectiveVersionAndLDFlags(t *testing.T) {
	if got := buildinfo.EffectiveVersion(); got == "" {
		t.Fatal("EffectiveVersion() returned empty string")
	}
	if !strings.HasSuffix(buildinfo.VersionTarget, "/internal/buildinfo.Version") || strings.HasPrefix(buildinfo.VersionTarget, ".") {
		t.Fatalf("unexpected VersionTarget %q", buildinfo.VersionTarget)
	}
	if _, err := buildinfo.LDFlags("bad ver"); err == nil {
		t.Fatal("LDFlags accepted invalid version")
	}
	gotFlags, err := buildinfo.LDFlags("1.2.3")
	wantFlags := "-s -w -X " + buildinfo.VersionTarget + "=1.2.3"
	if err != nil || gotFlags != wantFlags {
		t.Fatalf("LDFlags = (%q, %v), want %q", gotFlags, err, wantFlags)
	}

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

	tmp := t.TempDir()
	probeDir, err := os.MkdirTemp(".", "probe-") //nolint:usetesting // internal/buildinfo cannot be imported from t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(probeDir) })
	if err := os.WriteFile(filepath.Join(probeDir, "main.go"), []byte("package main\n\nimport (\n\t\"fmt\"\n\n\t\"github.com/fmind/dot/dot/internal/buildinfo\"\n)\n\nfunc main() { fmt.Println(\"dot version \" + buildinfo.EffectiveVersion()) }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	testkit.AcquireHeavy(t)
	builtBin := filepath.Join(tmp, "dot-versioned")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-ldflags", gotFlags, "-o", builtBin, "./"+probeDir)
	cmd.Env = testkit.RealHomeEnv(t)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build versioned failed: %v\n%s", err, out)
	}
	if out, err := exec.CommandContext(t.Context(), builtBin).Output(); err != nil {
		t.Fatalf("run versioned failed: %v", err)
	} else if string(out) != "dot version 1.2.3\n" {
		t.Fatalf("probe output = %q, want %q", string(out), "dot version 1.2.3\n")
	}
}
