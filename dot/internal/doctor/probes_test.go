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

	"github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/testkit"
)

const fixtureMainSrc = `package main

import (
	"fmt"
	"os"
	"path/filepath"
)

var (
	version = ""
	stamp   = ""
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--version" && version != "" {
		fmt.Printf("%s version %s\n", filepath.Base(os.Args[0]), version)
		return
	}
	if stamp != "" {
		fmt.Println(stamp)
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

func TestCheckBinaryFreshnessUnstampedAndMissingVersion(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src")
	writeFixtureModule(t, srcDir)

	unstamped := buildFixtureBinary(t, srcDir, filepath.Join(tmp, "dot-unstamped"), "")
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
	buildStamped := func(name, stamp string) string {
		t.Helper()
		return buildFixtureBinary(t, srcDir, filepath.Join(tmp, name), "-X main.stamp="+stamp)
	}

	realDot := buildStamped("dot-real", "dot-buildinfo/v1:19.0.0:"+digest+";")
	releaseDot := buildStamped("dot-release", "dot-buildinfo/v1:19.0.0:;")
	versionOnlyDot := buildFixtureBinary(t, srcDir, filepath.Join(tmp, "dot"), "-s -w -X main.version=19.0.0")
	nonExecDot := filepath.Join(tmp, "dot-non-exec")
	data, err := os.ReadFile(versionOnlyDot)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nonExecDot, data, 0o644); err != nil {
		t.Fatal(err)
	}
	shallowDot := buildStamped("dot-shallow", "dot-buildinfo/v1:dev:"+digest+";")
	shallowNoDigest := buildStamped("dot-shallow-nodig", "dot-buildinfo/v1:dev:;")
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
	fixtureDir := filepath.Join(tmp, "fixture")
	writeFixtureModule(t, fixtureDir)
	dotBin := buildFixtureBinary(t, fixtureDir, filepath.Join(binDir, "dot"), "-s -w -X main.version=19.0.0")
	binBytes, err := os.ReadFile(dotBin)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "with-secret"), binBytes, 0o755); err != nil {
		t.Fatal(err)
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

	write("dot/internal/review/review.schema.json", `{"type":"object","title":"changed"}`)
	assertBoth("modified embedded schema json", "fail", "stale")

	runGit("checkout", "--", "dot/internal/review/review.schema.json")
	write("dot/internal/foo.json", `{"untracked":true}`)
	assertBoth("untracked internal json", "fail", "stale")

	if err := os.Remove(filepath.Join(src, "dot/internal/foo.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, "dot/internal/testdata"), 0o755); err != nil {
		t.Fatal(err)
	}
	write("dot/internal/testdata/fixture.json", `{"fixture":true}`)
	assertBoth("untracked testdata json", "pass", "healthy")
}

func TestRunAuthSpecPropagatesContextCanceledEvenWhenParentCtxActive(t *testing.T) {
	t.Parallel()
	s := cli.New("", true, strings.NewReader(""), io.Discard, io.Discard)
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
