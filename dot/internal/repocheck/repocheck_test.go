package repocheck_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/repocheck"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func makeDotSource(t *testing.T, dir string) {
	t.Helper()
	writeFile(t, filepath.Join(dir, "mise.toml"), `
min_version = "2026.12.12"
[vars]
govulncheck_version = "v1.11.0"
`)
	writeFile(t, filepath.Join(dir, "mise.lock"), `
[[tools.dprint]]
version = "0.67.1"
[[tools.lefthook]]
version = "2.3.3"
`)
	writeFile(t, filepath.Join(dir, "dot_agents/AGENTS.md"), "# Global\n")
	writeFile(t, filepath.Join(dir, "skills/demo/SKILL.md"), "---\nname: demo\ndescription: Demo.\n---\n")
}

func TestRunRepoCheckDetectsDriftAndMinimalRepos(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "dot")
	makeDotSource(t, src)

	cleanRepo := filepath.Join(home, "clean")
	writeFile(t, filepath.Join(cleanRepo, "go.mod"), "module example.com/clean\n")
	writeFile(t, filepath.Join(cleanRepo, "mise.toml"), `
min_version = "2026.12.12"
[tool_config]
locked = true
[vars]
govulncheck_version = "v1.11.0"
[tools]
dprint = "0.67.1"
[tasks.upgrade]
run = ["dot tool mise upgrade"]
`)
	writeFile(t, filepath.Join(cleanRepo, "mise.lock"), "")
	writeFile(t, filepath.Join(cleanRepo, "lefthook.yml"), "")
	writeFile(t, filepath.Join(cleanRepo, "dprint.jsonc"), "{}")
	writeFile(t, filepath.Join(cleanRepo, ".betterleaks.toml"), "")
	writeFile(t, filepath.Join(cleanRepo, ".golangci.yml"), "")

	driftedRepo := filepath.Join(home, "drifted")
	writeFile(t, filepath.Join(driftedRepo, "go.mod"), "module example.com/drifted\n")
	writeFile(t, filepath.Join(driftedRepo, "mise.toml"), `
min_version = "2025.1.1"
[vars]
govulncheck_version = "v1.9.0"
[tools]
dprint = "0.65.0"
[tasks.upgrade]
run = ["go get -u ./..."]
`)

	minimalRepo := filepath.Join(home, "tap")
	if err := os.MkdirAll(minimalRepo, 0o755); err != nil {
		t.Fatal(err)
	}

	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" {
				return runner.CommandResult{Stdout: opts.Dir + "\n"}, nil
			}
			return runner.CommandResult{ReturnCode: 1}, nil
		},
	}

	var out bytes.Buffer
	st := &dotcli.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}}
	err := repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:  []string{cleanRepo, driftedRepo, minimalRepo},
		Source: src,
		AsJSON: true,
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	var rep repocheck.Report
	if uerr := json.Unmarshal(out.Bytes(), &rep); uerr != nil {
		t.Fatalf("unmarshal repocheck json: %v (%s)", uerr, out.String())
	}
	if rep.Passed || rep.Total != 3 || rep.Drifted != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	// Clean + minimal quiet text mode passes cleanly.
	out.Reset()
	if err := repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:  []string{cleanRepo, minimalRepo},
		Source: src,
		Quiet:  true,
	}); err != nil || !strings.Contains(out.String(), "All 2 repositories match baseline.") {
		t.Fatalf("clean quiet = (err=%v, out=%q)", err, out.String())
	}

	// Missing source checkout returns CodedError(not_found).
	err = repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:  []string{cleanRepo},
		Source: filepath.Join(home, "missing"),
	})
	if ce, ok := errors.AsType[*errs.CodedError](err); !ok || ce.Code != "not_found" {
		t.Fatalf("expected not_found CodedError, got %T: %v", err, err)
	}
}

func TestRunRepoCheckTextStacksContextAndSourceResolution(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "dot")
	makeDotSource(t, src)

	// Clean Go repo (PASS).
	cleanRepo := filepath.Join(home, "clean")
	writeFile(t, filepath.Join(cleanRepo, "go.mod"), "module example.com/clean\n")
	writeFile(t, filepath.Join(cleanRepo, "mise.toml"), `
min_version = "2026.12.12"
[tool_config]
locked = true
[tools]
dprint = "0.67.1"
[tasks.upgrade]
run = ["dot tool mise upgrade"]
`)
	writeFile(t, filepath.Join(cleanRepo, "mise.lock"), "")
	writeFile(t, filepath.Join(cleanRepo, "lefthook.yml"), "")
	writeFile(t, filepath.Join(cleanRepo, "dprint.jsonc"), "{}")
	writeFile(t, filepath.Join(cleanRepo, ".betterleaks.toml"), "")
	writeFile(t, filepath.Join(cleanRepo, ".golangci.yml"), "")

	// Warning-only Python/Tofu/JS repo (WARN) with tool ahead of canonical lock.
	warnRepo := filepath.Join(home, "warn")
	writeFile(t, filepath.Join(warnRepo, "pyproject.toml"), "[project]\nname = 'warn'\n")
	writeFile(t, filepath.Join(warnRepo, "versions.tf"), "")
	writeFile(t, filepath.Join(warnRepo, "package.json"), "{}")
	writeFile(t, filepath.Join(warnRepo, "mise.toml"), `
min_version = "2026.12.12"
[tool_config]
locked = true
[tools]
dprint = "0.67.2"
[tasks.upgrade]
run = ["echo manual"]
`)
	writeFile(t, filepath.Join(warnRepo, "mise.lock"), "")
	writeFile(t, filepath.Join(warnRepo, "lefthook.yml"), "")
	writeFile(t, filepath.Join(warnRepo, "dprint.jsonc"), "{}")
	writeFile(t, filepath.Join(warnRepo, "settings/betterleaks.toml"), "")

	// Drifted repo with table-form tool version and oversized local AGENTS.md (DRIFT).
	driftRepo := filepath.Join(home, "drift")
	writeFile(t, filepath.Join(driftRepo, "mise.toml"), `
min_version = "2026.12.12"
[tool_config]
locked = true
[tools]
dprint = { version = "0.65.0" }
[tasks.upgrade]
run = ["echo manual"]
`)
	writeFile(t, filepath.Join(driftRepo, "mise.lock"), "")
	writeFile(t, filepath.Join(driftRepo, "lefthook.yml"), "")
	writeFile(t, filepath.Join(driftRepo, "dprint.jsonc"), "{}")
	writeFile(t, filepath.Join(driftRepo, ".betterleaks.toml"), "")
	writeFile(t, filepath.Join(driftRepo, "AGENTS.md"), strings.Repeat("a", 21000))

	// Malformed mise.toml repo (DRIFT).
	badTomlRepo := filepath.Join(home, "badtoml")
	writeFile(t, filepath.Join(badTomlRepo, "mise.toml"), "not = [valid toml")

	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "chezmoi": "/usr/bin/chezmoi"},
		RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "chezmoi" {
				return runner.CommandResult{Stdout: src + "\n"}, nil
			}
			return runner.CommandResult{Stdout: opts.Dir + "\n"}, nil
		},
	}

	var out bytes.Buffer
	st := &dotcli.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
	err := repocheck.Run(t.Context(), st, repocheck.Options{
		Paths: []string{cleanRepo, warnRepo, driftRepo, badTomlRepo},
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	text := out.String()
	for _, want := range []string{"PASS", "WARN", "DRIFT", "python,tofu,js", "mise", "drift:", "warn:", "mise.toml: invalid TOML", "dprint: got 0.65.0 < canonical 0.67.1", "dprint: got 0.67.2 > canonical 0.67.1 (ahead of dot lock)", "local context budget exceeded"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in text report:\n%s", want, text)
		}
	}

	// Fallback to ~/.local/share/chezmoi when chezmoi binary is absent.
	defaultSrc := filepath.Join(home, ".local/share/chezmoi")
	makeDotSource(t, defaultSrc)
	rNoChezmoi := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(_ []string, opts runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: opts.Dir + "\n"}, nil
		},
	}
	out.Reset()
	stFallback := &dotcli.State{Home: home, Runner: rNoChezmoi, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
	if err := repocheck.Run(t.Context(), stFallback, repocheck.Options{Paths: []string{cleanRepo}}); err != nil {
		t.Fatalf("fallback source run failed: %v\n%s", err, out.String())
	}

	// Empty repository list renders "No repositories found.".
	out.Reset()
	emptyDir := filepath.Join(home, "empty")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	rEmpty := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(_ []string, _ runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{ReturnCode: 128}, nil
		},
	}
	stEmpty := &dotcli.State{Home: home, Runner: rEmpty, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
	if err := repocheck.Run(t.Context(), stEmpty, repocheck.Options{Source: src}); err != nil {
		t.Fatalf("empty repos run failed: %v", err)
	}
	if !strings.Contains(out.String(), "No repositories found.") {
		t.Fatalf("expected 'No repositories found.', got %q", out.String())
	}
}

func TestRunRepoCheckMissingMiseLockedPinsAndNoUpgradeHint(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "dot")
	makeDotSource(t, src)

	// Go repo missing mise.toml must report missing mise.toml + baseline drifts.
	noMiseGo := filepath.Join(home, "nomise-go")
	writeFile(t, filepath.Join(noMiseGo, "go.mod"), "module example.com/nomise\n")

	// Repo using "latest" + 2-segment pin audited against mise.lock, and [tasks.upgrade] without dot emits NO warning.
	lockedRepo := filepath.Join(home, "locked")
	writeFile(t, filepath.Join(lockedRepo, "mise.toml"), `
min_version = "2026.12.12"
[tool_config]
locked = true
[tools]
dprint = "latest"
lefthook = "2.3"
[tasks.upgrade]
run = ["echo independent"]
`)
	writeFile(t, filepath.Join(lockedRepo, "mise.lock"), `
[[tools.dprint]]
version = "0.66.0"
[[tools.lefthook]]
version = "2.3.3"
`)
	writeFile(t, filepath.Join(lockedRepo, "lefthook.yml"), "")
	writeFile(t, filepath.Join(lockedRepo, "dprint.jsonc"), "{}")
	writeFile(t, filepath.Join(lockedRepo, ".betterleaks.toml"), "")

	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(_ []string, opts runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: opts.Dir + "\n"}, nil
		},
	}
	var out bytes.Buffer
	st := &dotcli.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
	err := repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:  []string{noMiseGo, lockedRepo},
		Source: src,
		AsJSON: true,
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	var rep repocheck.Report
	if uerr := json.Unmarshal(out.Bytes(), &rep); uerr != nil {
		t.Fatal(uerr)
	}
	if len(rep.Repositories) != 2 {
		t.Fatalf("expected 2 repos, got %+v", rep.Repositories)
	}
	byName := make(map[string]repocheck.RepoResult, 2)
	for _, repo := range rep.Repositories {
		byName[repo.Name] = repo
	}
	if g := byName["nomise-go"]; g.Passed || !strings.Contains(strings.Join(g.Drifts, ";"), "missing mise.toml") || !strings.Contains(strings.Join(g.Drifts, ";"), "missing .golangci.yml") {
		t.Fatalf("unexpected nomise-go result: %+v", g)
	}
	if lk := byName["locked"]; lk.Passed || !strings.Contains(strings.Join(lk.Drifts, ";"), "dprint: got 0.66.0 < canonical 0.67.1") || len(lk.Warnings) != 0 {
		t.Fatalf("unexpected locked result (expected dprint drift and zero warnings): %+v", lk)
	}
}

func TestRunRepoCheckReportsCorruptMiseLock(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "dot")
	makeDotSource(t, src)

	corruptRepo := filepath.Join(home, "corrupt")
	writeFile(t, filepath.Join(corruptRepo, "mise.toml"), `
min_version = "2026.12.12"
[tool_config]
locked = true
[tools]
dprint = "latest"
`)
	writeFile(t, filepath.Join(corruptRepo, "mise.lock"), "not = [valid toml")
	writeFile(t, filepath.Join(corruptRepo, "lefthook.yml"), "")
	writeFile(t, filepath.Join(corruptRepo, "dprint.jsonc"), "{}")
	writeFile(t, filepath.Join(corruptRepo, ".betterleaks.toml"), "")

	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(_ []string, opts runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: opts.Dir + "\n"}, nil
		},
	}
	var out bytes.Buffer
	st := &dotcli.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
	err := repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:       []string{corruptRepo},
		Source:      src,
		SkipContext: true,
		AsJSON:      true,
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1) on corrupt mise.lock, got %v", err)
	}
	var rep repocheck.Report
	if uerr := json.Unmarshal(out.Bytes(), &rep); uerr != nil {
		t.Fatal(uerr)
	}
	if len(rep.Repositories) != 1 || !strings.Contains(strings.Join(rep.Repositories[0].Drifts, ";"), "mise.lock: invalid TOML") {
		t.Fatalf("expected corrupt mise.lock drift, got %+v", rep.Repositories)
	}
}
