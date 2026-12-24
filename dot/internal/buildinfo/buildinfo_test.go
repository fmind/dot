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

func TestComputeSourceDigestStableAndIgnoresTestsAndDist(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	mustWrite := func(rel, content string) {
		t.Helper()
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite("go.mod", "module example.com/test\n\ngo 1.27\n")
	mustWrite("internal/a/a.go", "package a\n")
	mustWrite("internal/a/a_test.go", "package a_test\n")
	mustWrite("internal/review/review.schema.json", `{"type":"object"}`)
	mustWrite("internal/review/testdata/fixture.json", `{"fixture":1}`)
	mustWrite("dist/out", "ignored")

	d1, err := buildinfo.ComputeSourceDigest(dir)
	if err != nil {
		t.Fatalf("ComputeSourceDigest: %v", err)
	}
	if len(d1) != 64 {
		t.Fatalf("digest len = %d, want 64", len(d1))
	}

	mustWrite("internal/a/a_test.go", "package a_test // modified\n")
	mustWrite("internal/review/testdata/fixture.json", `{"fixture":2}`)
	mustWrite("dist/out", "changed")
	d2, err := buildinfo.ComputeSourceDigest(dir)
	if err != nil {
		t.Fatalf("ComputeSourceDigest: %v", err)
	}
	if d1 != d2 {
		t.Fatalf("digest changed on test/testdata/dist edit: %s != %s", d1, d2)
	}

	mustWrite("internal/a/a.go", "package a // modified\n")
	d3, err := buildinfo.ComputeSourceDigest(dir)
	if err != nil {
		t.Fatalf("ComputeSourceDigest: %v", err)
	}
	if d1 == d3 {
		t.Fatal("digest did not change on source edit")
	}

	mustWrite("internal/review/review.schema.json", `{"type":"object","additionalProperties":false}`)
	d4, err := buildinfo.ComputeSourceDigest(dir)
	if err != nil {
		t.Fatalf("ComputeSourceDigest: %v", err)
	}
	if d3 == d4 {
		t.Fatal("digest did not change on embedded JSON asset edit")
	}
}

func TestReadBinaryMetaReadsStampOnTrimpathBinaries(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	nonGo := filepath.Join(tmp, "script.sh")
	if err := os.WriteFile(nonGo, []byte("#!/bin/sh\necho hi\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, _, isGo, err := buildinfo.ReadBinaryMeta(nonGo)
	if err != nil || isGo {
		t.Fatalf("non-Go binary = (isGo=%v, err=%v), want (false, nil)", isGo, err)
	}

	modDir := filepath.Join(tmp, "mod")
	if err := os.MkdirAll(modDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte("module example.com/probe\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stampSrc := "package main\nimport \"fmt\"\nvar stamp string\nfunc main() { fmt.Println(stamp) }\n"
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(stampSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	digest64 := strings.Repeat("a", 64)
	stampCases := []struct {
		name    string
		stamp   string
		wantVer string
		wantDig string
	}{
		{"local", "dot-buildinfo/v1:1.2.3:" + digest64 + ";", "1.2.3", digest64},
		{"release", "dot-buildinfo/v1:1.2.3:;", "1.2.3", ""},
		{"unstamped", "", "", ""},
	}
	for _, tc := range stampCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			testkit.AcquireHeavy(t)
			tbin := filepath.Join(tmp, "probe-"+tc.name)
			tflags := "-s -w"
			if tc.stamp != "" {
				tflags += " -X main.stamp=" + tc.stamp
			}
			tcmd := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-ldflags", tflags, "-o", tbin, ".")
			tcmd.Dir = modDir
			if out, err := tcmd.CombinedOutput(); err != nil {
				t.Fatalf("go build %s failed: %v\n%s", tc.name, err, out)
			}
			gotVer, gotDig, gotGo, err := buildinfo.ReadBinaryMeta(tbin)
			if err != nil {
				t.Fatalf("ReadBinaryMeta(%s): %v", tc.name, err)
			}
			if !gotGo || gotVer != tc.wantVer || gotDig != tc.wantDig {
				t.Fatalf("ReadBinaryMeta(%s) = (%q, %q, %v), want (%q, %q, true)", tc.name, gotVer, gotDig, gotGo, tc.wantVer, tc.wantDig)
			}
		})
	}
}

//nolint:paralleltest // mutates buildinfo.Version and buildinfo.Stamp to test EffectiveVersion branches
func TestEffectiveVersionStampedAndFallback(t *testing.T) {
	if got := buildinfo.EffectiveVersion(); got == "" {
		t.Fatal("EffectiveVersion() returned empty string")
	}

	digest64 := strings.Repeat("b", 64)
	gotStamp, err := buildinfo.FormatStamp("1.2.3", digest64)
	if err != nil || gotStamp != "dot-buildinfo/v1:1.2.3:"+digest64+";" {
		t.Fatalf("FormatStamp = (%q, %v)", gotStamp, err)
	}
	if _, err := buildinfo.FormatStamp("bad ver", digest64); err == nil {
		t.Fatal("FormatStamp accepted invalid version")
	}
	if _, err := buildinfo.FormatStamp("1.2.3", "short"); err == nil {
		t.Fatal("FormatStamp accepted invalid digest")
	}
	if !strings.HasSuffix(buildinfo.VersionTarget, "/internal/buildinfo.Version") || strings.HasPrefix(buildinfo.VersionTarget, ".") {
		t.Fatalf("unexpected VersionTarget %q", buildinfo.VersionTarget)
	}
	if !strings.HasSuffix(buildinfo.StampTarget, "/internal/buildinfo.Stamp") || strings.HasPrefix(buildinfo.StampTarget, ".") {
		t.Fatalf("unexpected StampTarget %q", buildinfo.StampTarget)
	}

	gotFlags, err := buildinfo.LDFlags("1.2.3", digest64)
	wantFlags := "-s -w -X " + buildinfo.StampTarget + "=dot-buildinfo/v1:1.2.3:" + digest64 + ";"
	if err != nil || gotFlags != wantFlags {
		t.Fatalf("LDFlags = (%q, %v), want %q", gotFlags, err, wantFlags)
	}

	// Test EffectiveVersion's Version/Stamp/fallback branches in-process and verify the real
	// linker seam on cmd/dot with a single stamped build instead of three compiles.
	origVer, origStamp := buildinfo.Version, buildinfo.Stamp
	t.Cleanup(func() { buildinfo.Version, buildinfo.Stamp = origVer, origStamp })
	buildinfo.Version, buildinfo.Stamp = "9.9.9", ""
	if got := buildinfo.EffectiveVersion(); got != "9.9.9" {
		t.Fatalf("EffectiveVersion(version) = %q, want 9.9.9", got)
	}
	buildinfo.Version, buildinfo.Stamp = "", "dot-buildinfo/v1:8.8.8:;"
	if got := buildinfo.EffectiveVersion(); got != "8.8.8" {
		t.Fatalf("EffectiveVersion(stamp) = %q, want 8.8.8", got)
	}
	buildinfo.Version, buildinfo.Stamp = "", ""
	if got := buildinfo.EffectiveVersion(); got != "dev" {
		t.Fatalf("EffectiveVersion(empty) = %q, want dev", got)
	}
	buildinfo.Version, buildinfo.Stamp = origVer, origStamp

	tmp := t.TempDir()
	testkit.AcquireHeavy(t)
	stampedBin := filepath.Join(tmp, "dot-stamped")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-ldflags", "-X "+buildinfo.StampTarget+"=dot-buildinfo/v1:1.2.3:;", "-o", stampedBin, "../../cmd/dot")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build stamped failed: %v\n%s", err, out)
	}
	if out, err := exec.CommandContext(t.Context(), stampedBin, "--version").Output(); err != nil {
		t.Fatalf("run stamped failed: %v", err)
	} else if string(out) != "dot version 1.2.3\n" {
		t.Fatalf("stamped dot --version = %q, want %q", string(out), "dot version 1.2.3\n")
	}
}
