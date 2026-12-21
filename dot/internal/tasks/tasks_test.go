package tasks_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/state"
	"github.com/fmind/dot/dot/internal/tasks"
)

type stubRunner struct {
	mu      sync.Mutex
	whichFn func(cmd string) (string, bool)
	runFn   func(args []string, opts runner.RunOptions) (runner.CommandResult, error)
	calls   [][]string
}

func (s *stubRunner) Which(cmd string) (string, bool) {
	if s.whichFn != nil {
		return s.whichFn(cmd)
	}
	return "/usr/bin/" + cmd, true
}

func (s *stubRunner) Run(_ context.Context, args []string, opts runner.RunOptions) (runner.CommandResult, error) {
	s.mu.Lock()
	s.calls = append(s.calls, args)
	s.mu.Unlock()
	if s.runFn != nil {
		return s.runFn(args, opts)
	}
	return runner.CommandResult{}, nil
}

func (s *stubRunner) Interactive(_ context.Context, _ []string, _ runner.InteractiveOptions) (int, error) {
	return 0, nil
}

func (s *stubRunner) RequiresTTY() bool { return false }

func writeSkillFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSkillContractsAndSync(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeSkillFile(t, filepath.Join(root, "dot_agents/AGENTS.md"), "# Persona\n")
	writeSkillFile(t, filepath.Join(root, "skills/fixture/SKILL.md"), "---\nname: fixture\ndescription: Validate fixture.\n---\n\n# Fixture\n\n<!-- guides:start -->\n<!-- guides:end -->\n")
	writeSkillFile(t, filepath.Join(root, "skills/fixture/references/guide.md"), "---\nname: guide\ndescription: Diagnose failure.\n---\n# Guide\n")

	var out, errBuf bytes.Buffer
	if err := tasks.RunSkillContracts(root, true, &out, &errBuf); err != nil {
		t.Fatalf("sync failed: %v\n%s", err, errBuf.String())
	}
	findings, count := tasks.RepositorySkillFindings(root)
	if count != 1 || len(findings) != 0 {
		t.Fatalf("count=%d findings=%v", count, findings)
	}

	// Unreachable file and bad bytecode order fail closed.
	writeSkillFile(t, filepath.Join(root, "skills/fixture/references/orphan.md"), "# Orphan\n")
	writeSkillFile(t, filepath.Join(root, "skills/fixture/scripts/_h.py"), "X = 1\n")
	writeSkillFile(t, filepath.Join(root, "skills/fixture/scripts/tool.py"), "import _h\nprint(_h.X)\n")
	skPath := filepath.Join(root, "skills/fixture/SKILL.md")
	b, _ := os.ReadFile(skPath)
	writeSkillFile(t, skPath, string(b)+"\n[tool](scripts/tool.py)\n")

	// Orphan dir without SKILL.md, symlink skill, and duplicate skill name across catalogs.
	writeSkillFile(t, filepath.Join(root, "skills/orphan/notes.md"), "stray\n")
	writeSkillFile(t, filepath.Join(root, ".agents/skills/fixture/SKILL.md"), "---\nname: fixture\ndescription: Dup.\n---\n# Dup\n")
	if err := os.Symlink(filepath.Join(root, "skills/fixture"), filepath.Join(root, "skills/sym")); err != nil {
		t.Fatal(err)
	}

	bad, _ := tasks.RepositorySkillFindings(root)
	joined := strings.Join(bad, "\n")
	for _, want := range []string{
		"not reachable",
		"sys.dont_write_bytecode = True",
		"no SKILL.md",
		"symbolic link is not allowed",
		"duplicate skill directory",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in findings:\n%s", want, joined)
		}
	}
}

func TestMiseRefreshAndSidecarsAndThemePin(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	raw := `[{"sidecars":[{"path":"locks/py/abc"}]}]`
	sidecars, err := tasks.ParseMiseSidecars(raw, tmp)
	if err != nil || len(sidecars) != 1 || sidecars[0] != "locks/py/abc" {
		t.Fatalf("ParseMiseSidecars = (%v, %v)", sidecars, err)
	}
	if _, err := tasks.ParseMiseSidecars(`[{"sidecars":[{"path":"../escape"}]}]`, tmp); err == nil {
		t.Fatal("expected escape rejection")
	}

	paths := tasks.ParseInstallPaths(`{"yazi":[{"active":true,"installed":true,"install_path":"/opt/yazi"}]}`)
	if paths["yazi"] != "/opt/yazi" {
		t.Fatalf("ParseInstallPaths = %v", paths)
	}

	revA := strings.Repeat("a", 40)
	revB := strings.Repeat("b", 40)
	tmpl := "{{ $rev := \"" + revA + "\" }}\n" +
		"[\".agents\"]\n    url = \"https://github.com/fmind/theme/archive/{{ $rev }}.tar.gz\"\n    checksum.sha256 = \"" + strings.Repeat("1", 64) + "\"\n" +
		"[\"f\"]\n    url = \"{{ $base }}/themes/fish/fmind.fish\"\n    checksum.sha256 = \"" + strings.Repeat("0", 64) + "\"\n"
	fakeArch := strings.Repeat("2", 64)
	pinned, err := tasks.PinTheme(tmpl, revB, func(string) ([]byte, error) { return []byte("theme"), nil }, func(string) (string, error) { return fakeArch, nil })
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("theme"))
	if !strings.Contains(pinned, revB) || !strings.Contains(pinned, fakeArch) || !strings.Contains(pinned, hex.EncodeToString(sum[:])) {
		t.Fatalf("unexpected pinned template:\n%s", pinned)
	}
}

func TestCheckChezmoiShellYAMLAndMiseAudit(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	r := &stubRunner{}
	if err := tasks.CheckChezmoi(t.Context(), root, r); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 2 || r.calls[0][1] != "init" || r.calls[1][1] != "apply" {
		t.Fatalf("unexpected chezmoi calls: %v", r.calls)
	}

	rErr := &stubRunner{runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{}, errors.New("boom")
	}}
	if err := tasks.CheckChezmoi(t.Context(), root, rErr); err == nil {
		t.Fatal("expected chezmoi error propagation")
	}

	// CheckShellYAML splits ~/.bashrc vs POSIX sh targets.
	writeSkillFile(t, filepath.Join(root, "configs/shell.yaml"),
		"- target: \"~/.profile\"\n  blocks:\n    - body: \"export A=1\\n\"\n"+
			"- target: \"~/.bashrc\"\n  blocks:\n    - body: \"export B=2\\n\"\n")
	r = &stubRunner{}
	if err := tasks.CheckShellYAML(t.Context(), root, r); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 2 || !slices.Contains(r.calls[0], "--shell=sh") || slices.Contains(r.calls[1], "--shell=sh") {
		t.Fatalf("unexpected shellcheck calls: %v", r.calls)
	}

	// CheckMiseAudit: clean, unfixed warn, fixable fail, invalid JSON, unexpected exit code.
	var errBuf bytes.Buffer
	rClean := &stubRunner{runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{Stdout: `{"vulnerabilities":[]}`}, nil
	}}
	if err := tasks.CheckMiseAudit(t.Context(), root, rClean, &errBuf); err != nil {
		t.Fatal(err)
	}

	rUnfixed := &stubRunner{runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{ReturnCode: 1, Stdout: `{"vulnerabilities":[{"tool":"foo","version":"1.0","id":"CVE-1","fixed":[]}]}`}, nil
	}}
	if err := tasks.CheckMiseAudit(t.Context(), root, rUnfixed, &errBuf); err != nil {
		t.Fatalf("unfixed advisory should only warn, got %v", err)
	}
	if !strings.Contains(errBuf.String(), "warn:") {
		t.Fatalf("expected warn output, got %q", errBuf.String())
	}

	errBuf.Reset()
	rFixed := &stubRunner{runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{ReturnCode: 1, Stdout: `{"vulnerabilities":[{"tool":"foo","version":"1.0","id":"CVE-2","fixed":["1.1"]}]}`}, nil
	}}
	if err := tasks.CheckMiseAudit(t.Context(), root, rFixed, &errBuf); err == nil || !strings.Contains(errBuf.String(), "fail:") {
		t.Fatalf("expected fixable failure, got err=%v stderr=%q", err, errBuf.String())
	}

	errBuf.Reset()
	rFixedStr := &stubRunner{runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{ReturnCode: 1, Stdout: `{"vulnerabilities":[{"tool":"foo","version":"1.0","id":"CVE-3","fixed":"1.2.3"}]}`}, nil
	}}
	if err := tasks.CheckMiseAudit(t.Context(), root, rFixedStr, &errBuf); err == nil || !strings.Contains(errBuf.String(), "fail:") {
		t.Fatalf("expected string fixed failure, got err=%v stderr=%q", err, errBuf.String())
	}

	// Global target stages dot_config/mise in an isolated ExactEnv directory with MISE_LOCKED=1.
	writeSkillFile(t, filepath.Join(root, "dot_config/mise/config.toml"), "[tools]\n")
	writeSkillFile(t, filepath.Join(root, "dot_config/mise/mise.lock"), "[tools]\n")
	var globalOpts []runner.RunOptions
	rGlobal := &stubRunner{runFn: func(_ []string, opts runner.RunOptions) (runner.CommandResult, error) {
		globalOpts = append(globalOpts, opts)
		return runner.CommandResult{Stdout: `{"vulnerabilities":[]}`}, nil
	}}
	if err := tasks.CheckMiseAudit(t.Context(), root, rGlobal, &errBuf); err != nil {
		t.Fatalf("global mise audit failed: %v", err)
	}
	if len(globalOpts) != 2 || !globalOpts[1].ExactEnv || globalOpts[1].Dir == "" || globalOpts[1].Env["MISE_LOCKED"] != "1" {
		t.Fatalf("global mise audit lacked isolation: %+v", globalOpts)
	}

	rBadJSON := &stubRunner{runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{Stdout: "{bad"}, nil
	}}
	if err := tasks.CheckMiseAudit(t.Context(), root, rBadJSON, &errBuf); err == nil {
		t.Fatal("expected invalid JSON failure")
	}

	rExit2 := &stubRunner{runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{ReturnCode: 2, Stderr: "broken"}, nil
	}}
	if err := tasks.CheckMiseAudit(t.Context(), root, rExit2, &errBuf); err == nil || !strings.Contains(err.Error(), "broken") {
		t.Fatalf("expected exit 2 failure preserving stderr, got %v", err)
	}
}

func TestValidateMiseLockAndCheckMiseGlobal(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	miseDir := filepath.Join(root, "dot_config/mise")
	writeSkillFile(t, filepath.Join(miseDir, "config.toml"),
		"[tools]\npython = \"3.15\"\n\"pypi:demo\" = { version = \"1.0\", python = \"3.15\" }\n")
	writeSkillFile(t, filepath.Join(miseDir, "mise.lock"),
		"[tools]\npython = [{ version = \"3.15.0\" }]\n\"pypi:demo\" = [{ version = \"1.0\", options = { python = \"3.15\" }, uv = { path = \"locks/py/keep\" } }]\n")
	writeSkillFile(t, filepath.Join(miseDir, "exact_locks/py/keep/uv.lock"), "ok\n")

	r := &stubRunner{}
	if err := tasks.CheckMiseGlobal(t.Context(), root, r); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 1 || !slices.Equal(r.calls[0], []string{"mise", "lock", "--global", "--check"}) {
		t.Fatalf("unexpected mise calls: %v", r.calls)
	}

	// Add orphan lock graph directory and orphan tool in mise.lock.
	writeSkillFile(t, filepath.Join(miseDir, "exact_locks/py/orphan/uv.lock"), "stale\n")
	writeSkillFile(t, filepath.Join(miseDir, "mise.lock"),
		"[tools]\npython = [{ version = \"3.15.0\" }]\nretired = [{ version = \"0.1\" }]\n\"pypi:demo\" = [{ version = \"1.0\", options = { python = \"3.15\" } }]\n")
	err := tasks.ValidateMiseLock(miseDir, "config.toml", true)
	if err == nil || !strings.Contains(err.Error(), "retired") || !strings.Contains(err.Error(), "orphan") {
		t.Fatalf("expected orphan tool and sidecar error, got %v", err)
	}

	if msg, err := tasks.UndeclaredMiseTools(root, []string{"missing"}); err != nil || !strings.Contains(msg, "missing") {
		t.Fatalf("UndeclaredMiseTools = (%q, %v)", msg, err)
	}
	if err := tasks.RefreshMiseLock(t.Context(), root, r, true, []string{"python"}); err == nil {
		t.Fatal("expected conflict error when both bump and tools are set")
	}
	if err := tasks.RefreshMiseLock(t.Context(), root, r, false, []string{"missing"}); err == nil {
		t.Fatal("expected error for undeclared tool")
	}
}

func TestRunCompletionsCheckAndWrite(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	var out bytes.Buffer
	s := state.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	s.Runner = &stubRunner{
		whichFn: func(cmd string) (string, bool) {
			switch cmd {
			case "trivy", "fish", "mise":
				return "/usr/bin/" + cmd, true
			default:
				return "", false
			}
		},
		runFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			switch args[0] {
			case "mise":
				if slices.Contains(args, "bin-paths") {
					return runner.CommandResult{Stdout: "/usr/bin\n"}, nil
				}
				return runner.CommandResult{Stdout: "{}"}, nil
			case "trivy":
				return runner.CommandResult{Stdout: "complete -c trivy\n"}, nil
			default:
				return runner.CommandResult{}, nil
			}
		},
	}

	if err := tasks.RunCompletions(t.Context(), s, true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Completion check passed") {
		t.Fatalf("unexpected check output: %s", out.String())
	}

	out.Reset()
	if err := tasks.RunCompletions(t.Context(), s, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".config/fish/completions/trivy.fish")); err != nil {
		t.Fatalf("expected trivy.fish written: %v", err)
	}

	// Generator failure aggregates cleanly.
	s.Runner = &stubRunner{
		whichFn: func(cmd string) (string, bool) { return "/usr/bin/" + cmd, cmd == "trivy" || cmd == "fish" },
		runFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "trivy" {
				return runner.CommandResult{}, errors.New("boom")
			}
			return runner.CommandResult{}, nil
		},
	}
	if err := tasks.RunCompletions(t.Context(), s, true); err == nil || !strings.Contains(err.Error(), "trivy") {
		t.Fatalf("expected trivy failure aggregation, got %v", err)
	}
}

func TestCopiedThemeRegistryMatchesRepo(t *testing.T) {
	t.Parallel()

	root, err := tasks.FindRoot()
	if err != nil {
		t.Skipf("not inside repo: %v", err)
	}
	cmd := exec.CommandContext(t.Context(), "git", "grep", "--untracked", "-l", "fmind/theme/blob/main/themes/", "--", ":!dot/")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git grep failed: %v", err)
	}
	got := strings.Fields(string(out))
	want := tasks.CopiedThemeSources()
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("copiedThemes = %v, git grep = %v", want, got)
	}
}
