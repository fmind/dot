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
	cmd.Env = testkit.RealHomeEnv(t)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build %s failed: %v\n%s", outPath, err, out)
	}
	return outPath
}

func TestCheckDotBinaryFreshnessMatrix(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src")
	writeFixtureModule(t, filepath.Join(srcDir, "dot"))

	runGit := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		cmd.Env = testkit.CleanGitEnv(tmp, "")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	runGit(srcDir, "init", "-b", "main")
	runGit(srcDir, "-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "add", ".")
	runGit(srcDir, "-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "-m", "init")

	unstamped := buildFixtureBinary(t, filepath.Join(srcDir, "dot"), filepath.Join(tmp, "dot-unstamped"), "")
	nonGo := filepath.Join(tmp, "dot-script")
	if err := os.WriteFile(nonGo, []byte("#!/bin/sh\necho hi\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	vcsClean := buildFixtureBinary(t, filepath.Join(srcDir, "dot"), filepath.Join(tmp, "dot-clean"), "-s -w -X main.version=19.0.0")

	s := app.New("", true, strings.NewReader(""), io.Discard, io.Discard)
	for _, tc := range []struct {
		name     string
		bin      string
		wantStat string
		wantCond string
	}{
		{"missing binary", filepath.Join(tmp, "missing"), "fail", "stale"},
		{"non-Go binary", nonGo, "fail", "stale"},
		{"clean vcs matching source", vcsClean, "pass", "healthy"},
	} {
		got, err := checkDotBinaryFreshness(t.Context(), s, tc.bin, srcDir)
		if err != nil {
			t.Fatalf("%s error: %v", tc.name, err)
		}
		if got.Status != tc.wantStat || got.Condition != tc.wantCond {
			t.Fatalf("%s = %+v, want %s/%s", tc.name, got, tc.wantStat, tc.wantCond)
		}
	}

	// Dirty build warns when committed tree matches HEAD, and fails when committed source drifts.
	if err := os.WriteFile(filepath.Join(srcDir, "dot", "main.go"), []byte(fixtureMainSrc+"\n// dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	vcsDirty := buildFixtureBinary(t, filepath.Join(srcDir, "dot"), filepath.Join(tmp, "dot-dirty"), "-s -w -X main.version=19.0.0")
	if got, err := checkDotBinaryFreshness(t.Context(), s, vcsDirty, srcDir); err != nil || got.Status != "warn" || got.Condition != "dirty" {
		t.Fatalf("dirty vcs = (%+v, %v), want warn/dirty", got, err)
	}
	runGit(srcDir, "-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "-am", "advance")
	if got, err := checkDotBinaryFreshness(t.Context(), s, vcsDirty, srcDir); err != nil || got.Status != "fail" || got.Condition != "stale" {
		t.Fatalf("drifted dirty vcs = (%+v, %v), want fail/stale", got, err)
	}
	if got, err := checkDotBinaryFreshness(t.Context(), s, vcsClean, srcDir); err != nil || got.Status != "fail" || got.Condition != "stale" {
		t.Fatalf("drifted clean vcs = (%+v, %v), want fail/stale", got, err)
	}

	// Unstamped binary outside VCS reports stale.
	plainDir := filepath.Join(tmp, "plain")
	writeFixtureModule(t, plainDir)
	plainBin := buildFixtureBinary(t, plainDir, filepath.Join(tmp, "dot-plain"), "")
	if got, err := checkDotBinaryFreshness(t.Context(), s, plainBin, srcDir); err != nil || got.Status != "fail" || got.Condition != "stale" {
		t.Fatalf("unstamped non-vcs = (%+v, %v), want fail/stale", got, err)
	}
	_ = unstamped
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

	src := filepath.Join(tmp, "src")
	if err := os.MkdirAll(filepath.Join(src, "dot/internal/review"), 0o755); err != nil {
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
		r, err := checkDotBinaryFreshness(t.Context(), s, dotBin, src)
		if err != nil {
			t.Fatalf("%s: checkDotBinaryFreshness error: %v", step, err)
		}
		if r.Status != wantStat || r.Condition != wantCond {
			t.Fatalf("%s: %s = %+v, want %s/%s", step, r.Name, r, wantStat, wantCond)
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

	write("dot/internal/review/review.schema.json", `{"type":"object","title":"changed"}`)
	assertDot("modified embedded schema json", "fail", "stale")

	runGit("checkout", "--", "dot/internal/review/review.schema.json")
	if err := os.MkdirAll(filepath.Join(src, "dot/internal/testkit"), 0o755); err != nil {
		t.Fatal(err)
	}
	write("dot/internal/testkit/helper.go", "package ignored\n")
	assertDot("untracked testkit sources", "pass", "healthy")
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

func TestResolveDoctorToolsPrefersDeployedConfigThenSource(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := t.TempDir()

	// Without deployed config or source, base tools are returned sorted.
	base := resolveDoctorTools(home, "", nil)
	if strings.Join(base, ",") != "agy,file,git,mise" {
		t.Fatalf("base tools = %v, want [agy file git mise]", base)
	}

	// With source checkout only, tools come from src/dot_config/mise/config.toml.
	srcCfg := filepath.Join(src, "dot_config", "mise", "config.toml")
	if err := os.MkdirAll(filepath.Dir(srcCfg), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srcCfg, []byte("[tools]\nripgrep = \"latest\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fromSrc := resolveDoctorTools(home, src, nil)
	if strings.Join(fromSrc, ",") != "agy,file,git,mise,rg" {
		t.Fatalf("source fallback tools = %v, want rg included", fromSrc)
	}

	// Deployed ~/.config/mise/config.toml takes precedence over source checkout.
	deployedCfg := filepath.Join(home, ".config", "mise", "config.toml")
	if err := os.MkdirAll(filepath.Dir(deployedCfg), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(deployedCfg, []byte("[tools]\nfnox = \"latest\"\nneovim = \"latest\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fromDeployed := resolveDoctorTools(home, src, nil)
	if strings.Join(fromDeployed, ",") != "agy,file,fnox,git,mise,nvim" {
		t.Fatalf("deployed tools = %v, want deployed fnox+nvim over source rg", fromDeployed)
	}
}
