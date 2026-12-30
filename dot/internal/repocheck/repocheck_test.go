package repocheck_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/repocheck"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

const canonicalGolangciYAML = `version: "2"
linters:
  settings:
    depguard:
      rules:
        stdlib-modern:
          deny:
            - pkg: encoding/json$
              desc: "use v2"
            - pkg: math/rand$
              desc: "use v2"
            - pkg: io/ioutil$
              desc: "use os/io"
            - pkg: github.com/google/uuid$
              desc: "use stdlib uuid"
            - pkg: github.com/pkg/errors$
              desc: "use stdlib errors"
            - pkg: log$
              desc: "use log/slog"
    forbidigo:
      analyze-types: true
      forbid:
        - pattern: ^http\.(Default(Client|Transport|ServeMux)|Handle(Func)?)$
          pkg: ^net/http$
          msg: "avoid globals"
        - pattern: ^filepath\.Walk$
          pkg: ^path/filepath$
          msg: "use WalkDir"
        - pattern: ^sort\.(Strings|Slice)$
          pkg: ^sort$
          msg: "use slices"
        - pattern: ^signal\.Ignore$
          pkg: ^os/signal$
          msg: "use signal.Notify"
`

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
`)
	writeFile(t, filepath.Join(dir, "mise.lock"), `
[[tools.dprint]]
version = "0.67.1"
[[tools.lefthook]]
version = "2.3.3"
`)
	writeFile(t, filepath.Join(dir, "dot_agents/AGENTS.md"), "# Global\n")
	writeFile(t, filepath.Join(dir, "skills/demo/SKILL.md"), "---\nname: demo\ndescription: Demo.\n---\n")
	writeFile(t, filepath.Join(dir, "dot/tools/govulncheck.mod"), "module example.com/dot/tools/govulncheck\n\ngo 1.27\n\nrequire golang.org/x/vuln v1.11.0 // indirect\n")
}

func writeCleanGoTools(t *testing.T, repo string) {
	t.Helper()
	writeFile(t, filepath.Join(repo, "tools/govulncheck.mod"), "module example.com/tools/govulncheck\n\ngo 1.27\n\nrequire golang.org/x/vuln v1.11.0 // indirect\n")
}

func TestRunRepoCheckDetectsDriftAndMinimalRepos(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "dot")
	makeDotSource(t, src)

	cleanRepo := filepath.Join(home, "clean")
	writeFile(t, filepath.Join(cleanRepo, "go.mod"), "module example.com/clean\n")
	writeCleanGoTools(t, cleanRepo)
	writeFile(t, filepath.Join(cleanRepo, "mise.toml"), `
min_version = "2026.12.12"
[settings]
minimum_release_age = "2d"
[tool_config]
locked = true
[task_config]
dir = "{{config_root}}"
[env]
GOTOOLCHAIN = "local"
[tools]
dprint = "0.67.1"
[tasks.upgrade]
run = ["echo manual"]
`)
	writeFile(t, filepath.Join(cleanRepo, "mise.lock"), "")
	writeFile(t, filepath.Join(cleanRepo, "lefthook.yml"), "")
	writeFile(t, filepath.Join(cleanRepo, "dprint.jsonc"), "{}")
	writeFile(t, filepath.Join(cleanRepo, ".betterleaks.toml"), "")
	writeFile(t, filepath.Join(cleanRepo, ".golangci.yml"), canonicalGolangciYAML)
	writeFile(t, filepath.Join(cleanRepo, "AGENTS.md"), "# AGENTS.md\n\nClean repo.\n\n## Principles\n\n- Stay clean.\n\n## Commands\n\n- `mise run all`\n\n## Layout\n\n- `go.mod`\n")

	driftedRepo := filepath.Join(home, "drifted")
	writeFile(t, filepath.Join(driftedRepo, "go.mod"), "module example.com/drifted\n")
	writeFile(t, filepath.Join(driftedRepo, "mise.toml"), `
min_version = "2025.1.1"
[tools]
dprint = "0.65.0"
[tasks.upgrade]
run = ["go get -u ./..."]
`)

	minimalRepo := filepath.Join(home, "tap")
	writeFile(t, filepath.Join(minimalRepo, "AGENTS.md"), "# AGENTS.md\n\nMinimal repo.\n\n## Principles\n\n- Stay minimal.\n\n## Commands\n\n- None.\n\n## Layout\n\n- Root files.\n")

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
	st := &app.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}}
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

	// Clean + minimal quiet text mode is silent on stdout.
	out.Reset()
	if err := repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:  []string{cleanRepo, minimalRepo},
		Source: src,
		Quiet:  true,
	}); err != nil || out.Len() != 0 {
		t.Fatalf("clean quiet = (err=%v, out=%q), want nil/empty", err, out.String())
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
	writeCleanGoTools(t, cleanRepo)
	writeFile(t, filepath.Join(cleanRepo, "mise.toml"), `
min_version = "2026.12.12"
[settings]
minimum_release_age = "2d"
[tool_config]
locked = true
[task_config]
dir = "{{config_root}}"
[env]
GOTOOLCHAIN = "local"
[tools]
dprint = "0.67.1"
[tasks.upgrade]
run = ["echo manual"]
`)
	writeFile(t, filepath.Join(cleanRepo, "mise.lock"), "")
	writeFile(t, filepath.Join(cleanRepo, "lefthook.yml"), "")
	writeFile(t, filepath.Join(cleanRepo, "dprint.jsonc"), "{}")
	writeFile(t, filepath.Join(cleanRepo, ".betterleaks.toml"), "")
	writeFile(t, filepath.Join(cleanRepo, ".golangci.yml"), canonicalGolangciYAML)
	writeFile(t, filepath.Join(cleanRepo, "AGENTS.md"), "# AGENTS.md\n\nClean repo.\n\n## Principles\n\n- Stay clean.\n\n## Commands\n\n- `mise run all`\n\n## Layout\n\n- `go.mod`\n")

	// Warning-only Python/Tofu/JS repo (WARN) with tool ahead of canonical lock.
	warnRepo := filepath.Join(home, "warn")
	writeFile(t, filepath.Join(warnRepo, "pyproject.toml"), "[project]\nname = 'warn'\n")
	writeFile(t, filepath.Join(warnRepo, "versions.tf"), "")
	writeFile(t, filepath.Join(warnRepo, "package.json"), "{}")
	writeFile(t, filepath.Join(warnRepo, "mise.toml"), `
min_version = "2026.12.12"
[settings]
minimum_release_age = "2d"
[tool_config]
locked = true
[task_config]
dir = "{{config_root}}"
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
[settings]
minimum_release_age = "2d"
[tool_config]
locked = true
[task_config]
dir = "{{config_root}}"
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
	st := &app.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
	err := repocheck.Run(t.Context(), st, repocheck.Options{
		Paths: []string{cleanRepo, warnRepo, driftRepo, badTomlRepo},
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	text := out.String()
	for _, want := range []string{"PASS", "WARN", "DRIFT", "python,tofu,js", "mise", "drift:", "warn:", "mise.toml: invalid TOML", "dprint: got 0.65.0 < canonical 0.67.1 (behind dot lock)", "dprint: got 0.67.2 > canonical 0.67.1 (ahead of dot lock)", "local context 5250 >= 5000"} {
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
	stFallback := &app.State{Home: home, Runner: rNoChezmoi, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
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
	stEmpty := &app.State{Home: home, Runner: rEmpty, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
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
[settings]
minimum_release_age = "2d"
[tool_config]
locked = true
[task_config]
dir = "{{config_root}}"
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
	st := &app.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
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
	if lk := byName["locked"]; !lk.Passed || len(lk.Drifts) != 0 || !strings.Contains(strings.Join(lk.Warnings, ";"), "dprint: got 0.66.0 < canonical 0.67.1 (behind dot lock)") {
		t.Fatalf("unexpected locked result (expected pass with dprint behind-lock warning): %+v", lk)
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
	st := &app.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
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

func TestRunRepoCheckEnvJSONRuntimeFloorsAndArbitre(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "dot")
	makeDotSource(t, src)
	writeFile(t, filepath.Join(src, "mise.lock"), `
[[tools.dprint]]
version = "0.67.1"
[[tools.go]]
version = "1.27.5"
[[tools.python]]
version = "3.15.2"
`)

	makeBase := func(name string) string {
		d := filepath.Join(home, name)
		writeFile(t, filepath.Join(d, "mise.toml"), "min_version = \"2026.12.12\"\n[settings]\nminimum_release_age = \"2d\"\n[tool_config]\nlocked = true\n[task_config]\ndir = \"{{config_root}}\"\n[tools]\ndprint = \"0.67.1\"\n")
		writeFile(t, filepath.Join(d, "mise.lock"), "")
		writeFile(t, filepath.Join(d, "lefthook.yml"), "")
		writeFile(t, filepath.Join(d, "dprint.jsonc"), "{}")
		writeFile(t, filepath.Join(d, ".betterleaks.toml"), "")
		return d
	}

	// Clean Go + Python library (>=3.12) + workflows + .github/arbitre.yaml + security.yml.
	clean := makeBase("clean")
	writeFile(t, filepath.Join(clean, "mise.toml"), "min_version = \"2026.12.12\"\n[settings]\nminimum_release_age = \"2d\"\n[tool_config]\nlocked = true\n[task_config]\ndir = \"{{config_root}}\"\n[env]\nGOTOOLCHAIN = \"local\"\n[tools]\ndprint = \"0.67.1\"\n[tasks.secure]\nrun = [\"echo ok\"]\n")
	writeFile(t, filepath.Join(clean, "go.mod"), "module example.com/clean\n\ngo 1.27\n")
	writeCleanGoTools(t, clean)
	writeFile(t, filepath.Join(clean, ".golangci.yml"), canonicalGolangciYAML)
	writeFile(t, filepath.Join(clean, "pyproject.toml"), "[project]\nname = \"clean\"\nrequires-python = \">=3.12\"\n")
	writeFile(t, filepath.Join(clean, ".github/workflows/ci.yml"), "name: ci\n")
	writeFile(t, filepath.Join(clean, ".github/workflows/security.yml"), "name: security\n")
	writeFile(t, filepath.Join(clean, ".github/arbitre.yaml"), "{}\n")

	// Drifted repo: stale go.mod, excluding requires-python, missing .github/arbitre.yaml.
	drifted := makeBase("drifted")
	writeFile(t, filepath.Join(drifted, "mise.toml"), "min_version = \"2026.12.12\"\n[settings]\nminimum_release_age = \"2d\"\n[tool_config]\nlocked = true\n[task_config]\ndir = \"{{config_root}}\"\n[env]\nGOTOOLCHAIN = \"local\"\n[tools]\ndprint = \"0.67.1\"\n")
	writeFile(t, filepath.Join(drifted, "go.mod"), "module example.com/drifted\n\ngo 1.26.3\n")
	writeFile(t, filepath.Join(drifted, ".golangci.yml"), canonicalGolangciYAML)
	writeFile(t, filepath.Join(drifted, "pyproject.toml"), "[project]\nname = \"old\"\nrequires-python = \">=3.13,<3.15\"\n")
	writeFile(t, filepath.Join(drifted, ".github/workflows/ci.yml"), "name: ci\n")

	// Ahead repo: warning-only Go 1.28 and Python >=3.16.
	ahead := makeBase("ahead")
	writeFile(t, filepath.Join(ahead, "mise.toml"), "min_version = \"2026.12.12\"\n[settings]\nminimum_release_age = \"2d\"\n[tool_config]\nlocked = true\n[task_config]\ndir = \"{{config_root}}\"\n[env]\nGOTOOLCHAIN = \"local\"\n[tools]\ndprint = \"0.67.1\"\n")
	writeFile(t, filepath.Join(ahead, "go.mod"), "module example.com/ahead\n\ngo 1.28\n")
	writeCleanGoTools(t, ahead)
	writeFile(t, filepath.Join(ahead, ".golangci.yml"), canonicalGolangciYAML)
	writeFile(t, filepath.Join(ahead, "pyproject.toml"), "[project]\nname = \"future\"\nrequires-python = \">=3.16\"\n")

	// Python repo missing requires-python and matching pinned >=3.15,<3.16.
	noReq := makeBase("noreq")
	writeFile(t, filepath.Join(noReq, "pyproject.toml"), "[project]\nname = \"noreq\"\n")

	pinnedPy := makeBase("pinnedpy")
	writeFile(t, filepath.Join(pinnedPy, "pyproject.toml"), "[project]\nname = \"pinnedpy\"\nrequires-python = \">=3.15,<3.16\"\n")

	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(_ []string, opts runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: opts.Dir + "\n"}, nil
		},
	}
	var out bytes.Buffer
	st := &app.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
	err := repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:       []string{clean, drifted, ahead, noReq, pinnedPy},
		Source:      src,
		SkipContext: true,
		AsJSON:      true,
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	var rep repocheck.Report
	if uerr := json.Unmarshal(out.Bytes(), &rep); uerr != nil {
		t.Fatal(uerr)
	}
	byName := make(map[string]repocheck.RepoResult, len(rep.Repositories))
	for _, item := range rep.Repositories {
		byName[item.Name] = item
	}
	if !byName["clean"].Passed || len(byName["clean"].Warnings) != 0 {
		t.Fatalf("expected clean repo pass/no warnings, got %+v", byName["clean"])
	}
	if !byName["pinnedpy"].Passed || len(byName["pinnedpy"].Warnings) != 0 {
		t.Fatalf("expected pinnedpy pass/no warnings, got %+v", byName["pinnedpy"])
	}
	drJoined := strings.Join(byName["drifted"].Drifts, "; ")
	for _, want := range []string{"go.mod go 1.26 < canonical 1.27", "requires-python", ".github/arbitre.yaml"} {
		if !strings.Contains(drJoined, want) {
			t.Fatalf("drifted missing %q in %+v", want, byName["drifted"].Drifts)
		}
	}
	if !byName["ahead"].Passed || len(byName["ahead"].Drifts) != 0 {
		t.Fatalf("ahead repo should pass with warnings only: %+v", byName["ahead"])
	}
	ahWarn := strings.Join(byName["ahead"].Warnings, "; ")
	if !strings.Contains(ahWarn, "go.mod go 1.28 > canonical 1.27") || !strings.Contains(ahWarn, "requires-python") {
		t.Fatalf("ahead missing floor warnings: %+v", byName["ahead"].Warnings)
	}
	if !strings.Contains(strings.Join(byName["noreq"].Drifts, "; "), "missing project.requires-python") {
		t.Fatalf("noreq missing requires-python drift: %+v", byName["noreq"].Drifts)
	}

	unlockedMinor := makeBase("unlockedminor")
	writeFile(t, filepath.Join(unlockedMinor, "mise.toml"), "min_version = \"2026.12.12\"\n[tool_config]\nlocked = true\n[tools]\ndprint = \"0.67.1\"\ngo = \"1.26\"\n")
	writeFile(t, filepath.Join(unlockedMinor, "mise.lock"), "[[tools.dprint]]\nversion = \"0.67.1\"\n")
	out.Reset()
	err = repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:       []string{unlockedMinor},
		Source:      src,
		SkipContext: true,
		AsJSON:      true,
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1) for unlocked minor pin, got %v", err)
	}
	var minorRep repocheck.Report
	if uerr := json.Unmarshal(out.Bytes(), &minorRep); uerr != nil {
		t.Fatal(uerr)
	}
	if !strings.Contains(strings.Join(minorRep.Repositories[0].Drifts, "; "), `tool go: unpinned "1.26" missing from mise.lock`) {
		t.Fatalf("expected unlocked minor pin drift, got %+v", minorRep.Repositories[0].Drifts)
	}
}

func TestRunRepoCheckTiersAndInvalidTier(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "dot")
	makeDotSource(t, src)

	// Lean Go repo without min_version and without tools/govulncheck.mod passes cleanly.
	leanGo := filepath.Join(home, "lean-go")
	writeFile(t, filepath.Join(leanGo, "go.mod"), "module example.com/lean\n")
	writeFile(t, filepath.Join(leanGo, "mise.toml"), "[settings]\nminimum_release_age = \"2d\"\n[tool_config]\nlocked = true\n[task_config]\ndir = \"{{config_root}}\"\n[env]\nGOTOOLCHAIN = \"local\"\n[tools]\ndprint = \"0.67.1\"\n")
	writeFile(t, filepath.Join(leanGo, "mise.lock"), "")
	writeFile(t, filepath.Join(leanGo, ".betterleaks.toml"), "")
	writeFile(t, filepath.Join(leanGo, ".golangci.yml"), canonicalGolangciYAML)

	stdGo := filepath.Join(home, "std-go")
	writeFile(t, filepath.Join(stdGo, "go.mod"), "module example.com/std\n")
	writeCleanGoTools(t, stdGo)
	writeFile(t, filepath.Join(stdGo, "mise.toml"), "min_version = \"2026.12.12\"\n[settings]\nminimum_release_age = \"2d\"\n[tool_config]\nlocked = true\n[task_config]\ndir = \"{{config_root}}\"\n[env]\nGOTOOLCHAIN = \"local\"\n[tools]\ndprint = \"0.67.1\"\n")
	writeFile(t, filepath.Join(stdGo, "mise.lock"), "")
	writeFile(t, filepath.Join(stdGo, ".betterleaks.toml"), "")
	writeFile(t, filepath.Join(stdGo, ".golangci.yml"), canonicalGolangciYAML)
	writeFile(t, filepath.Join(stdGo, "lefthook.yml"), "")
	writeFile(t, filepath.Join(stdGo, "dprint.jsonc"), "{}")

	minimalRepo := filepath.Join(home, "min-repo")
	if err := os.MkdirAll(minimalRepo, 0o755); err != nil {
		t.Fatal(err)
	}

	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(_ []string, opts runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: opts.Dir + "\n"}, nil
		},
	}
	var out bytes.Buffer
	st := &app.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}

	if err := repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:       []string{leanGo, stdGo, minimalRepo},
		Source:      src,
		SkipContext: true,
		AsJSON:      true,
	}); err != nil {
		t.Fatalf("auto tier run failed: %v out=%s", err, out.String())
	}
	var rep repocheck.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	gotTiers := make(map[string]string, len(rep.Repositories))
	for _, item := range rep.Repositories {
		gotTiers[item.Name] = item.Tier
	}
	if gotTiers["lean-go"] != "lean" || gotTiers["std-go"] != "standard" || gotTiers["min-repo"] != "minimal" {
		t.Fatalf("unexpected auto tiers: %+v", gotTiers)
	}

	// Text table includes TIER column.
	out.Reset()
	if err := repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:       []string{leanGo},
		Source:      src,
		SkipContext: true,
	}); err != nil || !strings.Contains(out.String(), "TIER") || !strings.Contains(out.String(), "lean") {
		t.Fatalf("text report missing TIER column: err=%v out=%q", err, out.String())
	}

	// Explicit --tier standard fails on lean repo missing lefthook.yml and dprint.jsonc.
	out.Reset()
	err := repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:       []string{leanGo},
		Source:      src,
		Tier:        "standard",
		SkipContext: true,
		AsJSON:      true,
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1) for --tier standard on lean repo, got %v", err)
	}
	if !strings.Contains(out.String(), "missing lefthook.yml") || !strings.Contains(out.String(), "missing dprint.jsonc") {
		t.Fatalf("expected standard tier drifts, got %s", out.String())
	}

	// Explicit --tier lean passes on std repo without requiring arbitre.yaml when workflow exists.
	writeFile(t, filepath.Join(leanGo, ".github/workflows/ci.yml"), "name: ci\n")
	out.Reset()
	if err := repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:       []string{leanGo},
		Source:      src,
		Tier:        "lean",
		SkipContext: true,
	}); err != nil {
		t.Fatalf("--tier lean should ignore missing workflow hygiene files: %v out=%s", err, out.String())
	}

	// Workflow-only repo with no code stack or mise.toml must auto-detect as standard (not minimal).
	wfOnly := filepath.Join(home, "wf-only")
	writeFile(t, filepath.Join(wfOnly, ".github/workflows/ci.yml"), "name: ci\n")
	out.Reset()
	err = repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:       []string{wfOnly},
		Source:      src,
		SkipContext: true,
		AsJSON:      true,
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1) for workflow-only repo, got %v", err)
	}
	if !strings.Contains(out.String(), `"tier":"standard"`) && !strings.Contains(out.String(), `"tier": "standard"`) {
		t.Fatalf("expected workflow-only repo tier=standard, got %s", out.String())
	}

	// Unpinned major-only spec missing from mise.lock must drift.
	majorOnly := filepath.Join(home, "major-only")
	writeFile(t, filepath.Join(majorOnly, "mise.toml"), "min_version = \"2026.12.12\"\n[tool_config]\nlocked = true\n[tools]\ndprint = \"0\"\n")
	writeFile(t, filepath.Join(majorOnly, "mise.lock"), "")
	writeFile(t, filepath.Join(majorOnly, ".betterleaks.toml"), "")
	out.Reset()
	err = repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:       []string{majorOnly},
		Source:      src,
		SkipContext: true,
		AsJSON:      true,
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 || !strings.Contains(out.String(), `unpinned \"0\" missing from mise.lock`) {
		t.Fatalf("expected unpinned major-only drift, got err=%v out=%s", err, out.String())
	}

	// Invalid --tier returns UsageError.
	if err := repocheck.Run(t.Context(), st, repocheck.Options{Paths: []string{leanGo}, Source: src, Tier: "bogus"}); err == nil {
		t.Fatal("expected usage error for invalid --tier")
	} else if _, ok := errors.AsType[*errs.UsageError](err); !ok {
		t.Fatalf("expected *errs.UsageError, got %T", err)
	}

	// Source pointing at repo/dot returns not_found with go -C dot hint.
	rootWithDot := t.TempDir()
	subDot := filepath.Join(rootWithDot, "dot")
	if err := os.MkdirAll(subDot, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(rootWithDot, "mise.toml"), "")
	writeFile(t, filepath.Join(rootWithDot, "mise.lock"), "")
	_, err = repocheck.LoadCanonicalPins(subDot)
	coded, ok := errors.AsType[*errs.CodedError](err)
	if !ok || coded.Code != "not_found" || coded.Hint != "Pass --source .. when running with go -C dot." {
		t.Fatalf("LoadCanonicalPins(dot/) = %v, want CodedError(not_found) with go -C dot hint", err)
	}
}

func TestRunRepoCheckExtendedStandardsAndWorkflows(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "dot")
	makeDotSource(t, src)
	writeFile(t, filepath.Join(src, "mise.lock"), `
[[tools.dprint]]
version = "0.67.1"
[[tools."github:fmind/supagents"]]
version = "5.0.0"
[[tools.go]]
version = "1.27.5"
[[tools.goreleaser]]
version = "2.20.7"
[[tools.opentofu]]
version = "1.13.13"
[[tools.typos]]
version = "1.53.0"
`)

	// Repo with .tflint.hcl, _.path (allowed), TRIVY_CONFIG = false (allowed), exact tool pins,
	// matching govulncheck tool directive, and ubuntu-24.04 workflow warning (PASS with 1 warning).
	okRepo := filepath.Join(home, "ok-ext")
	writeFile(t, filepath.Join(okRepo, "go.mod"), "module example.com/ok\n\ngo 1.27\n")
	writeCleanGoTools(t, okRepo)
	writeFile(t, filepath.Join(okRepo, ".tflint.hcl"), "")
	writeFile(t, filepath.Join(okRepo, "mise.toml"), `
min_version = "2026.12.12"
[settings]
minimum_release_age = "2d"
[tool_config]
locked = true
[task_config]
dir = "{{config_root}}"
[env]
_.path = ["{{config_root}}/.venv/bin"]
GOTOOLCHAIN = "local"
TRIVY_CONFIG = false
[tools]
"github:fmind/supagents" = "5.0.0"
goreleaser = "2.20.7"
opentofu = "1.13.13"
typos = "1.53.0"
[tasks.secure]
run = ["echo ok"]
[tasks.upgrade]
run = ["echo manual"]
`)
	writeFile(t, filepath.Join(okRepo, "mise.lock"), "")
	writeFile(t, filepath.Join(okRepo, "lefthook.yml"), "")
	writeFile(t, filepath.Join(okRepo, "dprint.jsonc"), "{}")
	writeFile(t, filepath.Join(okRepo, ".betterleaks.toml"), "")
	writeFile(t, filepath.Join(okRepo, ".golangci.yml"), canonicalGolangciYAML)
	writeFile(t, filepath.Join(okRepo, ".github/arbitre.yaml"), "{}\n")
	writeFile(t, filepath.Join(okRepo, ".github/workflows/ci.yml"), "jobs:\n  build:\n    runs-on: ubuntu-24.04\n")
	writeFile(t, filepath.Join(okRepo, ".github/workflows/security.yml"), "jobs:\n  scan:\n    runs-on: ubuntu-26.04\n")

	// Drifted repo violating all new rules.
	badRepo := filepath.Join(home, "bad-ext")
	writeFile(t, filepath.Join(badRepo, "go.mod"), "module example.com/bad\n\ngo 1.27\n\nrequire golang.org/x/vuln v1.9.0 // indirect\n\ntool golang.org/x/vuln/cmd/govulncheck\n")
	writeFile(t, filepath.Join(badRepo, "mise.toml"), `
min_version = "2026.12.12"
[tool_config]
locked = true
[env]
_.file = ".env"
TRIVY_CONFIG = "trivy.yaml"
[tools]
"github:fmind/supagents" = "4.0.0"
goreleaser = "2.20.6"
opentofu = "1.13.12"
typos = "1.52.0"
[tasks.upgrade]
run = ["mise upgrade --bump --pin --no-global --no-prune"]
`)
	writeFile(t, filepath.Join(badRepo, "mise.lock"), "")
	writeFile(t, filepath.Join(badRepo, "lefthook.yml"), "")
	writeFile(t, filepath.Join(badRepo, "dprint.jsonc"), "{}")
	writeFile(t, filepath.Join(badRepo, ".betterleaks.toml"), "")
	writeFile(t, filepath.Join(badRepo, ".golangci.yml"), `version: "1"
linters:
  settings:
    depguard:
      rules:
        stdlib-modern:
          deny:
            - pkg: encoding/json$
              desc: "use v2"
`)
	writeFile(t, filepath.Join(badRepo, ".github/arbitre.yaml"), "{}\n")
	writeFile(t, filepath.Join(badRepo, ".github/workflows/ci.yml"), "jobs:\n  build:\n    runs-on: ubuntu-26.04\n")
	writeFile(t, filepath.Join(badRepo, ".github/workflows/security.yml"), "jobs:\n  scan:\n    runs-on: ubuntu-26.04\n")

	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(_ []string, opts runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: opts.Dir + "\n"}, nil
		},
	}
	var out bytes.Buffer
	st := &app.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
	err := repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:       []string{okRepo, badRepo},
		Source:      src,
		SkipContext: true,
		AsJSON:      true,
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	var rep repocheck.Report
	if uerr := json.Unmarshal(out.Bytes(), &rep); uerr != nil {
		t.Fatal(uerr)
	}
	byName := make(map[string]repocheck.RepoResult, 2)
	for _, item := range rep.Repositories {
		byName[item.Name] = item
	}
	okRes := byName["ok-ext"]
	if !okRes.Passed || okRes.Stack != "go,tofu" {
		t.Fatalf("ok-ext should pass with stack go,tofu, got %+v", okRes)
	}
	badJoined := strings.Join(byName["bad-ext"].Drifts, "; ")
	badWarns := strings.Join(byName["bad-ext"].Warnings, "; ")
	for _, want := range []string{
		"[task_config]",
		"GOTOOLCHAIN",
		"_.file",
		"TRIVY_CONFIG",
		"mise upgrade",
		"govulncheck",
		"minimum_release_age",
		"[tasks.secure]",
		`.golangci.yml: version "1" != "2"`,
	} {
		if !strings.Contains(badJoined, want) {
			t.Fatalf("bad-ext missing drift %q in: %s", want, badJoined)
		}
	}
	for _, want := range []string{
		"github:fmind/supagents: got 4.0.0 < canonical 5.0.0 (behind dot lock)",
		"goreleaser: got 2.20.6 < canonical 2.20.7 (behind dot lock)",
		"opentofu: got 1.13.12 < canonical 1.13.13 (behind dot lock)",
		"typos: got 1.52.0 < canonical 1.53.0 (behind dot lock)",
	} {
		if !strings.Contains(badWarns, want) {
			t.Fatalf("bad-ext missing behind-lock warning %q in: %s", want, badWarns)
		}
	}
}

func TestRunRepoCheckGolangciAndMinimumReleaseAge(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "dot")
	makeDotSource(t, src)

	// Valid repo with extra exclusions.rules and minimum_release_age = "0d" (allowed during CVE patch).
	extraExcl := filepath.Join(home, "extra-excl")
	writeFile(t, filepath.Join(extraExcl, "go.mod"), "module example.com/extra\n\ngo 1.27\n")
	writeCleanGoTools(t, extraExcl)
	writeFile(t, filepath.Join(extraExcl, "mise.toml"), `
min_version = "2026.12.12"
[settings]
minimum_release_age = "0d"
[tool_config]
locked = true
[task_config]
dir = "{{config_root}}"
[env]
GOTOOLCHAIN = "local"
[tools]
dprint = "0.67.1"
[tasks.secure]
run = ["echo ok"]
`)
	writeFile(t, filepath.Join(extraExcl, "mise.lock"), "")
	writeFile(t, filepath.Join(extraExcl, "lefthook.yml"), "")
	writeFile(t, filepath.Join(extraExcl, "dprint.jsonc"), "{}")
	writeFile(t, filepath.Join(extraExcl, ".betterleaks.toml"), "")
	writeFile(t, filepath.Join(extraExcl, ".github/arbitre.yaml"), "{}\n")
	writeFile(t, filepath.Join(extraExcl, ".github/workflows/security.yml"), "name: security\n")
	writeFile(t, filepath.Join(extraExcl, ".golangci.yml"), canonicalGolangciYAML+`  exclusions:
    rules:
      - path: ^custom\.go$
        linters:
          - godox
`)

	// Repo with invalid .golangci.yml YAML.
	badYAML := filepath.Join(home, "bad-yaml")
	writeFile(t, filepath.Join(badYAML, "go.mod"), "module example.com/badyaml\n\ngo 1.27\n")
	writeFile(t, filepath.Join(badYAML, "mise.toml"), `
min_version = "2026.12.12"
[settings]
minimum_release_age = "2d"
[tool_config]
locked = true
[task_config]
dir = "{{config_root}}"
[env]
GOTOOLCHAIN = "local"
[tools]
dprint = "0.67.1"
`)
	writeFile(t, filepath.Join(badYAML, "mise.lock"), "")
	writeFile(t, filepath.Join(badYAML, ".betterleaks.toml"), "")
	writeFile(t, filepath.Join(badYAML, ".golangci.yml"), ":\t[invalid")

	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(_ []string, opts runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: opts.Dir + "\n"}, nil
		},
	}
	var out bytes.Buffer
	st := &app.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
	err := repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:       []string{extraExcl, badYAML},
		Source:      src,
		SkipContext: true,
		AsJSON:      true,
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	var rep repocheck.Report
	if uerr := json.Unmarshal(out.Bytes(), &rep); uerr != nil {
		t.Fatal(uerr)
	}
	byName := make(map[string]repocheck.RepoResult, 2)
	for _, item := range rep.Repositories {
		byName[item.Name] = item
	}
	if !byName["extra-excl"].Passed || len(byName["extra-excl"].Drifts) != 0 {
		t.Fatalf("extra-excl should pass with custom exclusions.rules and 0d release age: %+v", byName["extra-excl"])
	}
	if !strings.Contains(strings.Join(byName["extra-excl"].Warnings, "; "), "minimum_release_age is 0") {
		t.Fatalf("extra-excl with 0d release age should warn: %+v", byName["extra-excl"].Warnings)
	}
	if !strings.Contains(strings.Join(byName["bad-yaml"].Drifts, "; "), ".golangci.yml: invalid YAML") {
		t.Fatalf("bad-yaml missing invalid YAML drift: %+v", byName["bad-yaml"].Drifts)
	}
}

func TestRepocheckDynamicMapsAndIsolatedTools(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "dot")
	makeDotSource(t, src)

	appDir := filepath.Join(home, "app")
	writeFile(t, filepath.Join(appDir, "go.mod"), "module example.com/app\n\ngo 1.27\n\ntool golang.org/x/vuln/cmd/govulncheck\n")
	writeFile(t, filepath.Join(appDir, "mise.toml"), `
min_version = "2026.12.12"
[settings]
minimum_release_age = "2d"
[tool_config]
locked = true
[task_config]
dir = "{{config_root}}"
[env]
GOTOOLCHAIN = "local"
`)
	writeFile(t, filepath.Join(appDir, "mise.lock"), "")
	writeFile(t, filepath.Join(appDir, "lefthook.yml"), "")
	writeFile(t, filepath.Join(appDir, "dprint.jsonc"), "{}")
	writeFile(t, filepath.Join(appDir, ".betterleaks.toml"), "")
	writeFile(t, filepath.Join(appDir, "main.go"), "package main\n")

	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(_ []string, opts runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: opts.Dir + "\n"}, nil
		},
	}
	var out bytes.Buffer
	st := &app.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
	err := repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:       []string{appDir},
		Source:      src,
		SkipContext: true,
	})
	if err == nil {
		t.Fatal("expected repocheck drift error")
	}
	got := out.String()
	for _, want := range []string{
		"drift: go.mod: move tool golang.org/x/vuln/cmd/govulncheck to tools/govulncheck.mod",
		"drift: missing tools/govulncheck.mod",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing finding %q in output:\n%s", want, got)
		}
	}
}

func TestRunRepoCheckReportsUnreadableGoAndInvalidPyproject(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "dot")
	makeDotSource(t, src)
	writeFile(t, filepath.Join(src, "mise.lock"), `
[[tools.dprint]]
version = "0.67.1"
[[tools.lefthook]]
version = "2.3.3"
[[tools.python]]
version = "3.15.3"
`)

	appDir := filepath.Join(home, "broken")
	writeFile(t, filepath.Join(appDir, "go.mod"), "module example.com/broken\n\ngo 1.27\n")
	writeCleanGoTools(t, appDir)
	writeFile(t, filepath.Join(appDir, "mise.toml"), `min_version = "2026.12.12"
[settings]
minimum_release_age = "2d"
[tool_config]
locked = true
[task_config]
dir = "{{config_root}}"
[env]
GOTOOLCHAIN = "local"
`)
	writeFile(t, filepath.Join(appDir, "mise.lock"), "")
	writeFile(t, filepath.Join(appDir, ".betterleaks.toml"), "")
	writeFile(t, filepath.Join(appDir, ".golangci.yml"), canonicalGolangciYAML)
	writeFile(t, filepath.Join(appDir, "pyproject.toml"), "[project\nbad toml\n")
	// Use a directory named foo.go or unreadable file; symlinked .go is skipped, unreadable file fails closed.
	unreadable := filepath.Join(appDir, "secret.go")
	writeFile(t, unreadable, "package broken\n")
	if err := os.Chmod(unreadable, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(unreadable, 0o600) })

	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(_ []string, opts runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: opts.Dir + "\n"}, nil
		},
	}
	var out bytes.Buffer
	st := &app.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
	err := repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:       []string{appDir},
		Source:      src,
		SkipContext: true,
	})
	if err == nil {
		t.Fatalf("expected drift error, got nil; out=%s", out.String())
	}
	got := out.String()
	if !strings.Contains(got, "pyproject.toml: invalid TOML") {
		t.Fatalf("expected invalid pyproject.toml drift, got:\n%s", got)
	}
}

func TestRepoCheckSemverPseudoVersionLogAndMinReleaseAge(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "dot")
	writeFile(t, filepath.Join(src, "mise.toml"), "min_version = \"2026.12.12\"\n")
	writeFile(t, filepath.Join(src, "mise.lock"), "[[tools.go]]\nversion = \"1.26.0\"\n[[tools.dprint]]\nversion = \"0.67.1\"\n")
	writeFile(t, filepath.Join(src, "dot/tools/govulncheck.mod"), "module govulncheck\nrequire golang.org/x/vuln v1.1.0-0.20260101000000-abcdef123456\n")
	writeFile(t, filepath.Join(src, "dot_agents/AGENTS.md"), "# Global\n")
	writeFile(t, filepath.Join(src, "skills/demo/SKILL.md"), "---\nname: demo\ndescription: Demo.\n---\n")

	pins, err := repocheck.LoadCanonicalPins(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pins.GovulncheckVersion, "abcdef123456") {
		t.Fatalf("pseudo-version not captured: %+v", pins)
	}

	makeRepo := func(name, miseBody, lockBody, golangci string) string {
		dir := filepath.Join(home, name)
		writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/"+name+"\n\ngo 1.26\n")
		writeFile(t, filepath.Join(dir, "tools/govulncheck.mod"), "module g\nrequire golang.org/x/vuln v1.1.0-0.20260101000000-abcdef123456\n")
		writeFile(t, filepath.Join(dir, "mise.toml"), miseBody)
		writeFile(t, filepath.Join(dir, "mise.lock"), lockBody)
		writeFile(t, filepath.Join(dir, ".betterleaks.toml"), "")
		writeFile(t, filepath.Join(dir, ".golangci.yml"), golangci)
		return dir
	}

	pre := makeRepo("pre", "min_version = \"2026.12.12\"\n[settings]\nminimum_release_age = 2880\n[tool_config]\nlocked = true\n[task_config]\ndir = \"{{config_root}}\"\n[env]\nGOTOOLCHAIN = \"local\"\n[tools]\ngo = \"latest\"\ndprint = \"0.67.1\"\n", "[[tools.go]]\nversion = \"1.26.0-rc1\"\n[[tools.dprint]]\nversion = \"0.67.0\"\n", strings.Replace(canonicalGolangciYAML, "            - pkg: log$\n              desc: \"use log/slog\"\n", "", 1))
	negAge := makeRepo("negage", "min_version = \"2026.12.12\"\n[settings]\nminimum_release_age = -1\n[tool_config]\nlocked = true\n[task_config]\ndir = \"{{config_root}}\"\n[env]\nGOTOOLCHAIN = \"local\"\n", "", canonicalGolangciYAML)

	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(_ []string, opts runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: opts.Dir + "\n"}, nil
		},
	}
	var out bytes.Buffer
	st := &app.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
	_ = repocheck.Run(t.Context(), st, repocheck.Options{Paths: []string{pre, negAge}, Source: src, SkipContext: true, AsJSON: true})
	var rep repocheck.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]repocheck.RepoResult, len(rep.Repositories))
	for _, item := range rep.Repositories {
		byName[item.Name] = item
	}
	preDrifts := strings.Join(byName["pre"].Drifts, "\n")
	preWarns := strings.Join(byName["pre"].Warnings, "\n")
	if !strings.Contains(preDrifts, "mise.toml 0.67.1 != mise.lock 0.67.0") {
		t.Fatalf("pre missing dprint lock mismatch in:\n%s", preDrifts)
	}
	if !strings.Contains(preWarns, "1.26.0-rc1 < canonical 1.26.0 (behind dot lock)") {
		t.Fatalf("pre missing behind-lock warning in:\n%s", preWarns)
	}
	if strings.Contains(preDrifts, "minimum_release_age") {
		t.Fatalf("numeric minimum_release_age = 2880 should pass, got:\n%s", preDrifts)
	}
	if !strings.Contains(strings.Join(byName["negage"].Drifts, "\n"), "minimum_release_age") {
		t.Fatalf("negative minimum_release_age should drift, got: %+v", byName["negage"].Drifts)
	}
}

func TestRepoCheckFleetAlignmentRulesAndSubmoduleGo(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "dot")
	makeDotSource(t, src)
	writeFile(t, filepath.Join(src, "mise.lock"), "[[tools.dprint]]\nversion = \"0.67.1\"\n[[tools.go]]\nversion = \"1.27.5\"\n[[tools.python]]\nversion = \"3.15.2\"\n")

	// Sub-module Go repo (like fmind/dot's dot/ subdir) with clean Trivy, Dockerfile, and docs/ warnings.
	subGo := filepath.Join(home, "subgo")
	writeFile(t, filepath.Join(subGo, "sub/go.mod"), "module example.com/sub\n\ngo 1.27\n")
	writeFile(t, filepath.Join(subGo, "sub/tools/govulncheck.mod"), "module example.com/sub/tools/govulncheck\n\ngo 1.27\n\nrequire golang.org/x/vuln v1.11.0 // indirect\n")
	writeFile(t, filepath.Join(subGo, "sub/.golangci.yml"), canonicalGolangciYAML)
	writeFile(t, filepath.Join(subGo, "sub/main.go"), "package main\nvar dyn map[string]any\n")
	writeFile(t, filepath.Join(subGo, "mise.toml"), `
min_version = "2026.12.12"
[settings]
minimum_release_age = "2d"
[tool_config]
locked = true
[task_config]
dir = "{{config_root}}"
[env]
GOTOOLCHAIN = "local"
[tools]
dprint = "0.67.1"
`)
	writeFile(t, filepath.Join(subGo, "mise.lock"), "")
	writeFile(t, filepath.Join(subGo, "lefthook.yml"), "")
	writeFile(t, filepath.Join(subGo, "dprint.jsonc"), "{}")
	writeFile(t, filepath.Join(subGo, ".betterleaks.toml"), "")
	writeFile(t, filepath.Join(subGo, "trivy.yaml"), "scan:\n  scanners:\n    - vuln\n  file-patterns:\n    - 'gomod:tools/.*\\.mod$'\nvulnerability:\n  ignore-unfixed: true\n")
	writeFile(t, filepath.Join(subGo, "Dockerfile"), "FROM scratch\n")
	writeFile(t, filepath.Join(subGo, ".github/dependabot.yml"), "version: 2\nupdates:\n  - package-ecosystem: gomod\n")
	writeFile(t, filepath.Join(subGo, "docs/index.md"), "# Docs\n")

	// Misaligned repo violating dot-free, Python uv/ty, and Trivy rules.
	badAlign := filepath.Join(home, "badalign")
	writeFile(t, filepath.Join(badAlign, "go.mod"), "module example.com/badalign\n\ngo 1.27\n")
	writeCleanGoTools(t, badAlign)
	writeFile(t, filepath.Join(badAlign, ".golangci.yml"), canonicalGolangciYAML)
	writeFile(t, filepath.Join(badAlign, "mise.toml"), `
min_version = "2026.12.12"
[settings]
minimum_release_age = "2d"
[tool_config]
locked = true
[task_config]
dir = "{{config_root}}"
[env]
GOTOOLCHAIN = "local"
[tools]
dprint = "0.67.1"
[tasks.upgrade]
run = ["dot gws drive-upload report.html"]
`)
	writeFile(t, filepath.Join(badAlign, "mise.lock"), "")
	writeFile(t, filepath.Join(badAlign, "lefthook.yml"), "pre-commit:\n  jobs:\n    - name: p\n      run: dot privacy --staged\n")
	writeFile(t, filepath.Join(badAlign, ".mise/tasks/deploy.sh"), "#!/bin/sh\n\"$HOME/.local/bin/dot\" doctor\n")
	writeFile(t, filepath.Join(badAlign, "dprint.jsonc"), "{}")
	writeFile(t, filepath.Join(badAlign, ".betterleaks.toml"), "")
	writeFile(t, filepath.Join(badAlign, "uv.lock"), "")
	writeFile(t, filepath.Join(badAlign, "pyproject.toml"), "[project]\nname = \"bad\"\nrequires-python = \">=3.15\"\n[tool.uv]\nno-build = false\n[tool.ty.analysis]\nrespect-type-ignore-comments = true\n")
	writeFile(t, filepath.Join(badAlign, "trivy.yaml"), "scan:\n  scanners:\n    - vuln\n    - secret\nvulnerability:\n  ignore-unfixed: false\n")

	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(_ []string, opts runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: opts.Dir + "\n"}, nil
		},
	}
	var out bytes.Buffer
	st := &app.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
	err := repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:       []string{subGo, badAlign},
		Source:      src,
		SkipContext: true,
		AsJSON:      true,
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	var rep repocheck.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]repocheck.RepoResult, 2)
	for _, item := range rep.Repositories {
		byName[item.Name] = item
	}

	sg := byName["subgo"]
	if !sg.Passed || sg.Stack != "go" {
		t.Fatalf("subgo should pass with stack=go and warnings only, got %+v", sg)
	}
	sgWarns := strings.Join(sg.Warnings, "\n")
	for _, want := range []string{
		"Dockerfile present without hadolint",
		"Dockerfile present without docker ecosystem",
		"docs/ present without .vale.ini",
		"docs/ present without .typos.toml",
	} {
		if !strings.Contains(sgWarns, want) {
			t.Fatalf("subgo missing warning %q in:\n%s", want, sgWarns)
		}
	}

	badAlignDrifts := strings.Join(byName["badalign"].Drifts, "\n")
	for _, want := range []string{
		"mise.toml: must not depend on workstation-only dot CLI",
		"lefthook.yml: must not depend on workstation-only dot CLI",
		".mise/tasks/deploy.sh: must not depend on workstation-only dot CLI",
		"pyproject.toml: missing [tool.uv] exclude-newer",
		"pyproject.toml: missing [tool.uv] no-build = true",
		"pyproject.toml: set [tool.ty.analysis] respect-type-ignore-comments = false",
		"trivy.yaml: set vulnerability.ignore-unfixed = true",
		"trivy.yaml: remove secret from scan.scanners",
		"trivy.yaml: add gomod:tools/.*\\.mod$ to scan.file-patterns",
	} {
		if !strings.Contains(badAlignDrifts, want) {
			t.Fatalf("badalign missing drift %q in:\n%s", want, badAlignDrifts)
		}
	}
}

func TestRepoCheckSemverPySpecTOMLDatesAndSymlinks(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "dot")
	makeDotSource(t, src)
	writeFile(t, filepath.Join(src, "mise.lock"), "[[tools.go]]\nversion = \"1.26.0\"\n[[tools.python]]\nversion = \"3.15.2\"\n[[tools.dprint]]\nversion = \"0.67.1\"\n")

	// Go 1.26 vs canonical 1.26.0 must match cleanly; exclude-newer as TOML LocalDate must pass;
	// ~=3.14 (2-segment) allows 3.15.2 while !=3.15.* and ~=3.14.0 drift.
	compat := filepath.Join(home, "compat")
	writeFile(t, filepath.Join(compat, "go.mod"), "module example.com/compat\n\ngo 1.26\n")
	writeCleanGoTools(t, compat)
	writeFile(t, filepath.Join(compat, ".golangci.yml"), canonicalGolangciYAML)
	writeFile(t, filepath.Join(compat, "mise.toml"), "min_version = \"2026.12.12\"\n[settings]\nminimum_release_age = \"2d\"\n[tool_config]\nlocked = true\n[task_config]\ndir = \"{{config_root}}\"\n[env]\nGOTOOLCHAIN = \"local\"\n")
	writeFile(t, filepath.Join(compat, "mise.lock"), "")
	writeFile(t, filepath.Join(compat, ".betterleaks.toml"), "")
	writeFile(t, filepath.Join(compat, "uv.lock"), "")
	writeFile(t, filepath.Join(compat, "pyproject.toml"), "[project]\nname = \"compat\"\nrequires-python = \"~=3.14\"\n[tool.uv]\nexclude-newer = 2026-01-15\nno-build = true\n")

	excluded := filepath.Join(home, "excluded")
	writeFile(t, filepath.Join(excluded, "mise.toml"), "min_version = \"2026.12.12\"\n[settings]\nminimum_release_age = \"2d\"\n[tool_config]\nlocked = true\n[task_config]\ndir = \"{{config_root}}\"\n")
	writeFile(t, filepath.Join(excluded, "mise.lock"), "")
	writeFile(t, filepath.Join(excluded, ".betterleaks.toml"), "")
	writeFile(t, filepath.Join(excluded, "pyproject.toml"), "[project]\nname = \"excl\"\nrequires-python = \"!=3.15.2,~=3.14.0\"\n")

	if got := repocheck.FindDotCLIDependency("import \"github.com/fmind/dot/dot/internal/app\"", true); got == "" {
		t.Fatal("expected FindDotCLIDependency to catch github.com/fmind/dot import when includeRepoModule=true")
	}

	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(_ []string, opts runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: opts.Dir + "\n"}, nil
		},
	}
	var out bytes.Buffer
	st := &app.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
	_ = repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:       []string{compat, excluded},
		Source:      src,
		SkipContext: true,
		AsJSON:      true,
	})
	var rep repocheck.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]repocheck.RepoResult, 2)
	for _, item := range rep.Repositories {
		byName[item.Name] = item
	}
	if !byName["compat"].Passed {
		t.Fatalf("compat repo should pass with go 1.26, ~=3.14, and TOML date exclude-newer: %+v", byName["compat"])
	}
	exclDrifts := strings.Join(byName["excluded"].Drifts, "\n")
	for _, want := range []string{"!=3.15.2 excludes canonical 3.15.2", "~=3.14.0 excludes canonical 3.15.2"} {
		if !strings.Contains(exclDrifts, want) {
			t.Fatalf("excluded missing %q in:\n%s", want, exclDrifts)
		}
	}
}

func TestParseMiseReleaseAgeSeconds(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in      any
		wantSec int64
		wantSet bool
		wantOK  bool
	}{
		{nil, 0, false, true},
		{"2d", 172800, true, true},
		{"0d", 0, true, true},
		{int64(30), 1800, true, true},
		{int(10), 600, true, true},
		{uint64(5), 300, true, true},
		{"bogus", 0, true, false},
		{int64(-1), 0, true, false},
		{true, 0, true, false},
	} {
		secs, set, ok := repocheck.ParseMiseReleaseAgeSeconds(tc.in)
		if secs != tc.wantSec || set != tc.wantSet || ok != tc.wantOK {
			t.Errorf("ParseMiseReleaseAgeSeconds(%#v) = (%d, %v, %v), want (%d, %v, %v)", tc.in, secs, set, ok, tc.wantSec, tc.wantSet, tc.wantOK)
		}
	}
}

func TestRepoCheckAgentsLayoutLineLimitAndDotLeak(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	src := filepath.Join(home, "dot")
	makeDotSource(t, src)

	makeRepo := func(name string) string {
		dir := filepath.Join(home, name)
		writeFile(t, filepath.Join(dir, "mise.toml"), "min_version = \"2026.12.12\"\n[settings]\nminimum_release_age = \"2d\"\n[tool_config]\nlocked = true\n[task_config]\ndir = \"{{config_root}}\"\n[tools]\ndprint = \"0.67.1\"\n")
		writeFile(t, filepath.Join(dir, "mise.lock"), "")
		writeFile(t, filepath.Join(dir, "lefthook.yml"), "")
		writeFile(t, filepath.Join(dir, "dprint.jsonc"), "{}")
		writeFile(t, filepath.Join(dir, ".betterleaks.toml"), "")
		return dir
	}

	// Compliant repo with optional ## Gotchas and fenced ## Example inside code block.
	validGotchas := makeRepo("valid-gotchas")
	writeFile(t, filepath.Join(validGotchas, "AGENTS.md"), "# AGENTS.md\n\nDemo tool.\n\nKeeps specs clean.\n\n## Principles\n\n- **Rule**: Detail.\n\n```markdown\n## Fake heading inside code fence\n```\n\n## Commands\n\n- `mise run all`\n\n## Layout\n\n- `cmd/`\n\n## Gotchas\n\n- **Trap**: Watch out.\n")

	// Missing AGENTS.md warns without failing Passed.
	noAgents := makeRepo("no-agents")

	// Wrong H2 order, extra H2, >50 lines, and dot CLI leak (drift + warnings).
	badAgents := makeRepo("bad-agents")
	var bad strings.Builder
	bad.WriteString("# AGENTS.md\n\nBad repo.\n\n## Principles\n\n## Authority\n\n## Commands\n\n- Run `dot context --check`.\n\n## Layout\n\n")
	for range 45 {
		bad.WriteString("- filler\n")
	}
	writeFile(t, filepath.Join(badAgents, "AGENTS.md"), bad.String())

	// Brain repo (bf.yaml) skips code-repo H2 layout warning even with custom headings.
	brainRepo := makeRepo("brain")
	writeFile(t, filepath.Join(brainRepo, "bf.yaml"), "version: 27\n")
	writeFile(t, filepath.Join(brainRepo, "AGENTS.md"), "# AGENTS.md\n\nPersonal brain.\n\n## Knowledge\n\n- Notes.\n")

	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(_ []string, opts runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: opts.Dir + "\n"}, nil
		},
	}
	var out bytes.Buffer
	st := &app.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
	err := repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:  []string{validGotchas, noAgents, badAgents, brainRepo},
		Source: src,
		AsJSON: true,
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1) from bad-agents dot CLI drift, got %v", err)
	}
	var rep repocheck.Report
	if uerr := json.Unmarshal(out.Bytes(), &rep); uerr != nil {
		t.Fatal(uerr)
	}
	byName := make(map[string]repocheck.RepoResult, len(rep.Repositories))
	for _, item := range rep.Repositories {
		byName[item.Name] = item
	}

	if vg := byName["valid-gotchas"]; !vg.Passed || len(vg.Warnings) != 0 {
		t.Fatalf("valid-gotchas should pass with zero warnings: %+v", vg)
	}
	if na := byName["no-agents"]; !na.Passed || !strings.Contains(strings.Join(na.Warnings, "\n"), "missing AGENTS.md") {
		t.Fatalf("no-agents should pass with missing AGENTS.md warning: %+v", na)
	}
	if br := byName["brain"]; !br.Passed || len(br.Warnings) != 0 {
		t.Fatalf("brain repo with bf.yaml should skip H2 layout warning: %+v", br)
	}
	badAgentsRes := byName["bad-agents"]
	if badAgentsRes.Passed {
		t.Fatalf("bad-agents should fail Passed due to dot CLI leak in AGENTS.md: %+v", badAgentsRes)
	}
	if drifts := strings.Join(badAgentsRes.Drifts, "\n"); !strings.Contains(drifts, "AGENTS.md: must not depend on workstation-only dot CLI") {
		t.Fatalf("bad-agents missing dot CLI drift: %+v", badAgentsRes.Drifts)
	}
	warns := strings.Join(badAgentsRes.Warnings, "\n")
	for _, want := range []string{
		"Local AGENTS.md is ",
		"(> 50 target)",
		"AGENTS.md: expected H2 sections Principles, Commands, Layout (optional Gotchas); got Principles, Authority, Commands, Layout",
	} {
		if !strings.Contains(warns, want) {
			t.Fatalf("bad-agents missing warning %q in:\n%s", want, warns)
		}
	}
}
