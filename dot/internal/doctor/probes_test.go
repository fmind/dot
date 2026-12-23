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

	"github.com/fmind/dot/dot/internal/buildinfo"
	"github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/runner"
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
	s := cli.New("", true, strings.NewReader(""), io.Discard, io.Discard)
	got, err := checkBinaryFreshness(t.Context(), s, "dot", unstamped, srcDir, "19.0.0", "abc", nil)
	if err != nil {
		t.Fatalf("checkBinaryFreshness error: %v", err)
	}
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
			"-ldflags", "-X "+buildinfo.StampTarget+"="+stamp,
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
	versionOnlyDot := filepath.Join(tmp, "dot-version-only")
	vcmd := exec.CommandContext(
		t.Context(),
		"go", "build",
		"-trimpath",
		"-ldflags", "-s -w -X "+buildinfo.VersionTarget+"=19.0.0",
		"-o", versionOnlyDot, "./cmd/dot",
	)
	vcmd.Dir = filepath.Join("..", "..")
	if out, err := vcmd.CombinedOutput(); err != nil {
		t.Fatalf("go build dot-version-only failed: %v\n%s", err, out)
	}
	nonExecDot := filepath.Join(tmp, "dot-non-exec")
	data, err := os.ReadFile(versionOnlyDot)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nonExecDot, data, 0o644); err != nil {
		t.Fatal(err)
	}
	shallowDot := buildDot("dot-shallow", "dot-buildinfo/v1:dev:"+digest+";")
	shallowNoDigest := buildDot("dot-shallow-nodig", "dot-buildinfo/v1:dev:;")
	cleanTag := func() (tagTreeStatus, string, error) { return tagTreeClean, "", nil }
	staleTag := func() (tagTreeStatus, string, error) { return tagTreeStale, "", nil }
	unknownTag := func() (tagTreeStatus, string, error) { return tagTreeUnknown, "git diff failed (exit 128)", nil }

	cases := []struct {
		name      string
		bin       string
		sourceVer string
		sourceDig string
		tagCheck  func() (tagTreeStatus, string, error)
		wantStat  string
		wantCond  string
		wantSub   string
	}{
		{name: "missing binary", bin: filepath.Join(tmp, "missing"), sourceVer: "", sourceDig: digest, wantStat: "fail", wantCond: "stale"},
		{name: "missing source version and digest", bin: realDot, sourceVer: "", sourceDig: "", wantStat: "fail", wantCond: "broken"},
		{name: "matching version and digest", bin: realDot, sourceVer: "19.0.0", sourceDig: digest, wantStat: "pass", wantCond: "healthy"},
		{name: "mismatched digest", bin: realDot, sourceVer: "19.0.0", sourceDig: otherDigest, wantStat: "fail", wantCond: "stale"},
		{name: "matching digest with mismatched version", bin: realDot, sourceVer: "19.1.0", sourceDig: digest, wantStat: "fail", wantCond: "stale"},
		{name: "release binary matching tag", bin: releaseDot, sourceVer: "19.0.0", sourceDig: digest, tagCheck: cleanTag, wantStat: "pass", wantCond: "healthy"},
		{name: "version-only release binary matching tag", bin: versionOnlyDot, sourceVer: "19.0.0", sourceDig: digest, tagCheck: cleanTag, wantStat: "pass", wantCond: "healthy"},
		{name: "version-only release binary with stale source tree", bin: versionOnlyDot, sourceVer: "19.0.0", sourceDig: digest, tagCheck: staleTag, wantStat: "fail", wantCond: "stale"},
		{name: "version-only release binary with unverified source tree", bin: versionOnlyDot, sourceVer: "19.0.0", sourceDig: digest, tagCheck: unknownTag, wantStat: "fail", wantCond: "broken", wantSub: "git diff failed"},
		{name: "version-only release binary mismatched tag", bin: versionOnlyDot, sourceVer: "19.1.0", sourceDig: digest, tagCheck: cleanTag, wantStat: "fail", wantCond: "stale"},
		{name: "version-only non-executable binary", bin: nonExecDot, sourceVer: "19.0.0", sourceDig: digest, tagCheck: cleanTag, wantStat: "fail", wantCond: "broken", wantSub: "version probe"},
		{name: "release binary mismatched tag", bin: releaseDot, sourceVer: "19.1.0", sourceDig: digest, tagCheck: cleanTag, wantStat: "fail", wantCond: "stale"},
		{name: "release binary missing tag", bin: releaseDot, sourceVer: "", sourceDig: digest, wantStat: "fail", wantCond: "broken"},
		{name: "shallow dev stamp matching digest", bin: shallowDot, sourceVer: "", sourceDig: digest, wantStat: "pass", wantCond: "healthy"},
		{name: "shallow dev stamp mismatched digest", bin: shallowDot, sourceVer: "", sourceDig: otherDigest, wantStat: "fail", wantCond: "stale"},
		{name: "dev stamp without digest", bin: shallowNoDigest, sourceVer: "19.0.0", sourceDig: digest, wantStat: "fail", wantCond: "stale"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := checkBinaryFreshness(t.Context(), s, "dot", tc.bin, srcDir, tc.sourceVer, tc.sourceDig, tc.tagCheck)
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
	dotModDir := filepath.Join("..", "..")
	for _, name := range []string{"dot", "with-secret"} {
		outBin := filepath.Join(binDir, name)
		cmd := exec.CommandContext(
			t.Context(),
			"go", "build",
			"-trimpath",
			"-ldflags", "-s -w -X "+buildinfo.VersionTarget+"=19.0.0",
			"-o", outBin, "./cmd/"+name,
		)
		cmd.Dir = dotModDir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build %s failed: %v\n%s", name, err, out)
		}
	}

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
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	write("dot/go.mod", "module example.com/fake\ngo 1.27\n")
	write("dot/go.sum", "")
	write("dot/main.go", "package main\nfunc main() {}\n")
	write("README.md", "# demo\n")
	runGit("init", "-b", "main")
	runGit("-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "add", ".")
	runGit("-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "-m", "init")
	runGit("-c", "tag.gpgsign=false", "tag", "v19.0.0")

	s := cli.New("", true, strings.NewReader(""), io.Discard, io.Discard)
	assertBoth := func(step, wantStat, wantCond string) {
		t.Helper()
		results, err := checkInstalledBinaries(t.Context(), s, home, src)
		if err != nil {
			t.Fatalf("%s: checkInstalledBinaries error: %v", step, err)
		}
		if len(results) != 2 {
			t.Fatalf("%s: got %d results (%+v), want 2", step, len(results), results)
		}
		for _, r := range results {
			if r.Status != wantStat || r.Condition != wantCond {
				t.Fatalf("%s: %s = %+v, want %s/%s", step, r.Name, r, wantStat, wantCond)
			}
		}
	}

	assertBoth("at tag", "pass", "healthy")

	write("README.md", "# updated docs\n")
	runGit("-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "-am", "docs only")
	assertBoth("docs commit past tag", "pass", "healthy")

	write("dot/main.go", "package main\nfunc main() { println(1) }\n")
	assertBoth("dirty dot/main.go", "fail", "stale")

	runGit("checkout", "--", "dot/main.go")
	write("dot/extra.go", "package main\nfunc helper() {}\n")
	assertBoth("untracked dot/extra.go", "fail", "stale")

	if err := os.Remove(filepath.Join(src, "dot/extra.go")); err != nil {
		t.Fatal(err)
	}
	write("dot/extra_test.go", "package main\n")
	assertBoth("untracked dot/extra_test.go", "pass", "healthy")

	if err := os.MkdirAll(filepath.Join(src, "dot/internal"), 0o755); err != nil {
		t.Fatal(err)
	}
	write("dot/internal/extra.go", "package internal\n")
	assertBoth("untracked nested dot/internal/extra.go", "fail", "stale")

	if err := os.Remove(filepath.Join(src, "dot/internal/extra.go")); err != nil {
		t.Fatal(err)
	}
	write("dot/go.mod", "module example.com/fake\ngo 1.27\n// changed\n")
	assertBoth("modified dot/go.mod", "fail", "stale")

	runGit("checkout", "--", "dot/go.mod")
	assertBoth("restored clean against tag", "pass", "healthy")
}

type stubAuthRunner struct{}

func (stubAuthRunner) Which(cmd string) (string, bool) { return "/usr/bin/" + cmd, true }
func (stubAuthRunner) Run(context.Context, []string, runner.RunOptions) (runner.CommandResult, error) {
	return runner.CommandResult{}, nil
}

func (stubAuthRunner) Interactive(context.Context, []string, runner.InteractiveOptions) (int, error) {
	return 0, nil
}
func (stubAuthRunner) RequiresTTY() bool { return false }

func TestRunAuthSpecPropagatesContextCanceledEvenWhenParentCtxActive(t *testing.T) {
	t.Parallel()
	s := cli.New("", true, strings.NewReader(""), io.Discard, io.Discard)
	s.Runner = stubAuthRunner{}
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
