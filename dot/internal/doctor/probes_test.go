package doctor

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/testkit"
)

const fixtureMainSrc = `package main

import (
	"fmt"
	"os"
	"path/filepath"
)

var version = ""

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--version" && version != "" {
		fmt.Printf("%s version %s\n", filepath.Base(os.Args[0]), version)
	}
}
`

func writeFixtureModule(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/fake\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(fixtureMainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
}

func buildFixtureBinary(t *testing.T, modDir, outPath, ldflags string) string {
	t.Helper()
	args := []string{"build", "-trimpath"}
	if ldflags != "" {
		args = append(args, "-ldflags", ldflags)
	}
	args = append(args, "-o", outPath, ".")
	cmd := exec.CommandContext(t.Context(), "go", args...)
	cmd.Dir = modDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build %s failed: %v\n%s", outPath, err, out)
	}
	return outPath
}

func TestCheckBinaryFreshnessMatrix(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src")
	writeFixtureModule(t, srcDir)

	unstamped := buildFixtureBinary(t, srcDir, filepath.Join(tmp, "dot-unstamped"), "")
	versionOnlyDot := buildFixtureBinary(t, srcDir, filepath.Join(tmp, "dot"), "-s -w -X main.version=19.0.0")
	nonGo := filepath.Join(tmp, "dot-script")
	if err := os.WriteFile(nonGo, []byte("#!/bin/sh\necho hi\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	nonExecDot := filepath.Join(tmp, "dot-non-exec")
	data, err := os.ReadFile(versionOnlyDot)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nonExecDot, data, 0o644); err != nil {
		t.Fatal(err)
	}

	vcsDir := filepath.Join(tmp, "vcs")
	writeFixtureModule(t, vcsDir)
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = vcsDir
		cmd.Env = testkit.CleanGitEnv(tmp, "")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-b", "main")
	runGit("-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "add", ".")
	runGit("-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "-m", "init")
	for _, sub := range []string{"clean", "dirty"} {
		if err := os.MkdirAll(filepath.Join(tmp, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	vcsClean := buildFixtureBinary(t, vcsDir, filepath.Join(tmp, "clean", "dot"), "-s -w -X main.version=19.0.0")
	if err := os.WriteFile(filepath.Join(vcsDir, "main.go"), []byte(fixtureMainSrc+"\n// dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	vcsDirty := buildFixtureBinary(t, vcsDir, filepath.Join(tmp, "dirty", "dot"), "-s -w -X main.version=19.0.0")

	cleanRef := func(string) (tagTreeStatus, string, error) { return tagTreeClean, "", nil }
	staleRef := func(string) (tagTreeStatus, string, error) { return tagTreeStale, "", nil }
	unknownRef := func(string) (tagTreeStatus, string, error) { return tagTreeUnknown, "git diff failed (exit 128)", nil }
	s := app.New("", true, strings.NewReader(""), io.Discard, io.Discard)

	cases := []struct {
		name           string
		bin            string
		sourceVer      string
		refCheck       func(string) (tagTreeStatus, string, error)
		committedCheck func(string) (tagTreeStatus, string, error)
		wantStat       string
		wantCond       string
		wantSub        string
	}{
		{name: "missing binary", bin: filepath.Join(tmp, "missing"), sourceVer: "19.0.0", wantStat: "fail", wantCond: "stale"},
		{name: "non-Go binary", bin: nonGo, sourceVer: "19.0.0", wantStat: "fail", wantCond: "stale"},
		{name: "unstamped binary", bin: unstamped, sourceVer: "19.0.0", wantStat: "fail", wantCond: "stale"},
		{name: "version-only release matching tag", bin: versionOnlyDot, sourceVer: "19.0.0", refCheck: cleanRef, wantStat: "pass", wantCond: "healthy"},
		{name: "version-only release stale tree", bin: versionOnlyDot, sourceVer: "19.0.0", refCheck: staleRef, wantStat: "fail", wantCond: "stale"},
		{name: "version-only release unverified tree", bin: versionOnlyDot, sourceVer: "19.0.0", refCheck: unknownRef, wantStat: "fail", wantCond: "broken", wantSub: "git diff failed"},
		{name: "version-only release mismatched tag", bin: versionOnlyDot, sourceVer: "19.1.0", refCheck: cleanRef, wantStat: "fail", wantCond: "stale"},
		{name: "version-only release missing tag", bin: versionOnlyDot, sourceVer: "", refCheck: cleanRef, wantStat: "fail", wantCond: "broken"},
		{name: "version-only non-executable binary", bin: nonExecDot, sourceVer: "19.0.0", refCheck: cleanRef, wantStat: "fail", wantCond: "broken", wantSub: "version probe"},
		{name: "clean vcs matching source", bin: vcsClean, sourceVer: "19.0.0", refCheck: cleanRef, wantStat: "pass", wantCond: "healthy"},
		{name: "clean vcs stale source", bin: vcsClean, sourceVer: "19.0.0", refCheck: staleRef, wantStat: "fail", wantCond: "stale"},
		{name: "clean vcs mismatched version", bin: vcsClean, sourceVer: "19.1.0", refCheck: cleanRef, wantStat: "fail", wantCond: "stale"},
		{name: "clean vcs shallow no tag", bin: vcsClean, sourceVer: "", refCheck: cleanRef, wantStat: "pass", wantCond: "healthy"},
		{name: "dirty vcs warns when committed tree matches", bin: vcsDirty, sourceVer: "19.0.0", committedCheck: cleanRef, wantStat: "warn", wantCond: "dirty"},
		{name: "dirty vcs fails when committed tree drifted", bin: vcsDirty, sourceVer: "19.0.0", committedCheck: staleRef, wantStat: "fail", wantCond: "stale"},
		{name: "dirty vcs broken when committed check fails", bin: vcsDirty, sourceVer: "19.0.0", committedCheck: unknownRef, wantStat: "fail", wantCond: "broken", wantSub: "git diff failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := checkBinaryFreshness(t.Context(), s, "dot", tc.bin, srcDir, tc.sourceVer, tc.refCheck, tc.committedCheck)
			if err != nil {
				t.Fatalf("checkBinaryFreshness(%s) error: %v", tc.name, err)
			}
			if got.Status != tc.wantStat || got.Condition != tc.wantCond {
				t.Fatalf("checkBinaryFreshness(%s) = %+v, want %s/%s", tc.name, got, tc.wantStat, tc.wantCond)
			}
			if tc.wantSub != "" && !strings.Contains(got.Details, tc.wantSub) {
				t.Fatalf("checkBinaryFreshness(%s).Details = %q, want substring %q", tc.name, got.Details, tc.wantSub)
			}
		})
	}
}

func TestCheckInstalledBinariesReleaseFreshness(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	binDir := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fixtureDir := filepath.Join(tmp, "fixture")
	writeFixtureModule(t, fixtureDir)
	_ = buildFixtureBinary(t, fixtureDir, filepath.Join(binDir, "dot"), "-s -w -X main.version=19.0.0")

	src := filepath.Join(tmp, "src")
	if err := os.MkdirAll(filepath.Join(src, "dot"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(rel, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(src, rel), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = src
		cmd.Env = testkit.CleanGitEnv(home, "")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	if err := os.MkdirAll(filepath.Join(src, "dot/internal/review"), 0o755); err != nil {
		t.Fatal(err)
	}
	write("dot/go.mod", "module example.com/fake\ngo 1.27\n")
	write("dot/go.sum", "")
	write("dot/main.go", "package main\nfunc main() {}\n")
	write("dot/internal/review/review.schema.json", `{"type":"object"}`)
	write("README.md", "# demo\n")
	runGit("init", "-b", "main")
	runGit("-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "add", ".")
	runGit("-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "-m", "init")
	runGit("-c", "tag.gpgsign=false", "tag", "v19.0.0")

	s := app.New("", true, strings.NewReader(""), io.Discard, io.Discard)
	assertDot := func(step, wantStat, wantCond string) {
		t.Helper()
		results, err := checkInstalledBinaries(t.Context(), s, home, src)
		if err != nil {
			t.Fatalf("%s: checkInstalledBinaries error: %v", step, err)
		}
		if len(results) != 1 {
			t.Fatalf("%s: got %d results (%+v), want 1", step, len(results), results)
		}
		for _, r := range results {
			if r.Status != wantStat || r.Condition != wantCond {
				t.Fatalf("%s: %s = %+v, want %s/%s", step, r.Name, r, wantStat, wantCond)
			}
		}
	}

	assertDot("at tag", "pass", "healthy")

	write("README.md", "# updated docs\n")
	runGit("-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "-am", "docs only")
	assertDot("docs commit past tag", "pass", "healthy")

	write("dot/main.go", "package main\nfunc main() { println(1) }\n")
	assertDot("dirty dot/main.go", "fail", "stale")

	runGit("checkout", "--", "dot/main.go")
	write("dot/extra.go", "package main\nfunc helper() {}\n")
	assertDot("untracked dot/extra.go", "fail", "stale")

	if err := os.Remove(filepath.Join(src, "dot/extra.go")); err != nil {
		t.Fatal(err)
	}
	write("dot/extra_test.go", "package main\n")
	assertDot("untracked dot/extra_test.go", "pass", "healthy")

	if err := os.MkdirAll(filepath.Join(src, "dot/internal"), 0o755); err != nil {
		t.Fatal(err)
	}
	write("dot/internal/extra.go", "package internal\n")
	assertDot("untracked nested dot/internal/extra.go", "fail", "stale")

	if err := os.Remove(filepath.Join(src, "dot/internal/extra.go")); err != nil {
		t.Fatal(err)
	}
	write("dot/go.mod", "module example.com/fake\ngo 1.27\n// changed\n")
	assertDot("modified dot/go.mod", "fail", "stale")

	runGit("checkout", "--", "dot/go.mod")
	assertDot("restored clean against tag", "pass", "healthy")

	write("dot/internal/review/review.schema.json", `{"type":"object","title":"changed"}`)
	assertDot("modified embedded schema json", "fail", "stale")

	runGit("checkout", "--", "dot/internal/review/review.schema.json")
	write("dot/internal/foo.json", `{"untracked":true}`)
	assertDot("untracked internal json", "fail", "stale")

	if err := os.Remove(filepath.Join(src, "dot/internal/foo.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, "dot/internal/testdata"), 0o755); err != nil {
		t.Fatal(err)
	}
	write("dot/internal/testdata/fixture.json", `{"fixture":true}`)
	assertDot("untracked testdata json", "pass", "healthy")

	for _, rel := range []string{"dot/cmd/tasks/tasks.go", "dot/internal/testkit/helper.go"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(src, rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		write(rel, "package ignored\n")
	}
	assertDot("untracked tasks and testkit sources", "pass", "healthy")
}

func TestRunAuthSpecPropagatesContextCanceledEvenWhenParentCtxActive(t *testing.T) {
	t.Parallel()
	s := app.New("", true, strings.NewReader(""), io.Discard, io.Discard)
	s.Runner = &testkit.FakeRunner{}
	_, err := runAuthSpec(t.Context(), s, authSpec{
		label:   "gh",
		tool:    "gh",
		enabled: true,
		fn: func(context.Context) (bool, *CheckResult, error) {
			return false, nil, context.Canceled
		},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("runAuthSpec err = %v, want context.Canceled", err)
	}
}
