package tasks_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/tasks"
)

type stubRunner struct {
	mu          sync.Mutex
	whichFn     func(cmd string) (string, bool)
	runFn       func(args []string, opts runner.RunOptions) (runner.CommandResult, error)
	interFn     func(args []string, opts runner.InteractiveOptions) (int, error)
	calls       [][]string
	interactive [][]string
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

func (s *stubRunner) Interactive(_ context.Context, args []string, opts runner.InteractiveOptions) (int, error) {
	s.mu.Lock()
	s.interactive = append(s.interactive, args)
	s.mu.Unlock()
	if s.interFn != nil {
		return s.interFn(args, opts)
	}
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
		"duplicate skill name",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in findings:\n%s", want, joined)
		}
	}
	// Sync rejects GUIDE.md missing description instead of writing <nil> into SKILL.md.
	nilRoot := t.TempDir()
	nilSkill := filepath.Join(nilRoot, "skills/bad/SKILL.md")
	writeSkillFile(t, filepath.Join(nilRoot, "dot_agents/AGENTS.md"), "# Persona\n")
	writeSkillFile(t, nilSkill, "---\nname: bad\ndescription: Bad skill.\n---\n\n# Bad\n\n<!-- guides:start -->\n<!-- guides:end -->\n")
	writeSkillFile(t, filepath.Join(nilRoot, "skills/bad/references/sub/GUIDE.md"), "---\nname: sub\n---\n# Sub\n")
	out.Reset()
	errBuf.Reset()
	if err := tasks.RunSkillContracts(nilRoot, true, &out, &errBuf); err == nil {
		t.Fatal("expected sync failure when GUIDE.md omits description")
	}
	afterNil, _ := os.ReadFile(nilSkill)
	if strings.Contains(string(afterNil), "<nil>") {
		t.Fatalf("sync wrote <nil> into SKILL.md:\n%s", afterNil)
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

	revA := strings.Repeat("a", 40)
	revB := strings.Repeat("b", 40)
	tmpl := "{{ $rev := \"" + revA + "\" }}\n" +
		"[\".agents\"]\n    url = \"https://github.com/fmind/theme/archive/{{ $rev }}.tar.gz\"\n    checksum.sha256 = \"" + strings.Repeat("1", 64) + "\"\n"
	fakeArch := strings.Repeat("2", 64)
	pinned, err := tasks.PinTheme(tmpl, revB, func(string) (string, error) { return fakeArch, nil })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pinned, revB) || !strings.Contains(pinned, fakeArch) {
		t.Fatalf("unexpected pinned template:\n%s", pinned)
	}
}

func TestCheckShellYAMLAndMiseAudit(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	// CheckShellYAML splits ~/.bashrc vs POSIX sh targets and avoids collisions across OS entries sharing a target.
	writeSkillFile(t, filepath.Join(root, "configs/shell.yaml"),
		"- target: \"~/.profile\"\n  os: linux\n  blocks:\n    - body: \"export A=1\\n\"\n"+
			"- target: \"~/.profile\"\n  os: darwin\n  blocks:\n    - body: \"export A=2\\n\"\n"+
			"- target: \"~/.bashrc\"\n  blocks:\n    - body: \"export B=2\\n\"\n")
	r := &stubRunner{}
	if err := tasks.CheckShellYAML(t.Context(), root, r); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 3 || !slices.Contains(r.calls[0], "--shell=sh") || !slices.Contains(r.calls[1], "--shell=sh") || slices.Contains(r.calls[2], "--shell=sh") {
		t.Fatalf("unexpected shellcheck calls: %v", r.calls)
	}
	if r.calls[0][len(r.calls[0])-1] == r.calls[1][len(r.calls[1])-1] {
		t.Fatalf("OS-scoped shell.yaml entries collided on temp filename: %v", r.calls)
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

	rExit1Err := &stubRunner{runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{ReturnCode: 1, Stderr: "Error: OSV API rate limited\n"}, nil
	}}
	if err := tasks.CheckMiseAudit(t.Context(), root, rExit1Err, &errBuf); err == nil ||
		!strings.Contains(err.Error(), "exit 1") ||
		!strings.Contains(err.Error(), "OSV API rate limited") ||
		strings.Contains(err.Error(), "invalid JSON") {
		t.Fatalf("expected exit 1 failure preserving stderr without invalid JSON, got %v", err)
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
	if diff := cmp.Diff([][]string{{"mise", "lock", "--global", "--check"}}, r.calls); diff != "" {
		t.Fatalf("mise calls mismatch (-want +got):\n%s", diff)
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

	// End-to-end RefreshMiseLock stages source, syncs sidecars back, and prunes stale sidecars.
	rPublish := &stubRunner{runFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
		if slices.Contains(args, "--sidecars") {
			newSidecar := filepath.Join(opts.Dir, "locks/py/new/uv.lock")
			writeSkillFile(t, newSidecar, "new-lock\n")
			return runner.CommandResult{Stdout: `[{"sidecars":[{"path":"locks/py/new"}]}]`}, nil
		}
		if slices.Contains(args, "--yes") {
			writeSkillFile(t, filepath.Join(opts.Dir, "mise.lock"),
				"[tools]\npython = [{ version = \"3.15.1\" }]\n\"pypi:demo\" = [{ version = \"1.1\", options = { python = \"3.15\" }, uv = { path = \"locks/py/new\" } }]\n")
		}
		return runner.CommandResult{}, nil
	}}
	if err := tasks.RefreshMiseLock(t.Context(), root, rPublish, false, nil); err != nil {
		t.Fatalf("RefreshMiseLock publish failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(miseDir, "exact_locks/py/new/uv.lock")); err != nil {
		t.Fatalf("expected new sidecar published: %v", err)
	}
	if _, err := os.Stat(filepath.Join(miseDir, "exact_locks/py/keep/uv.lock")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected old keep sidecar pruned, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(miseDir, "exact_locks/py/orphan/uv.lock")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected orphan sidecar pruned, err=%v", err)
	}
	lockData, err := os.ReadFile(filepath.Join(miseDir, "mise.lock"))
	if err != nil || !strings.Contains(string(lockData), "3.15.1") {
		t.Fatalf("expected updated mise.lock, got (%q, %v)", lockData, err)
	}
}

func TestBuildAndDeployBinaries(t *testing.T) {
	t.Parallel()

	// BuildBinaries derives version from git describe (falling back to dev), stamps ldflags, and builds both binaries.
	root := t.TempDir()
	writeSkillFile(t, filepath.Join(root, "dot/go.mod"), "module github.com/fmind/dot/dot\n\ngo 1.27\n")
	writeSkillFile(t, filepath.Join(root, "dot/main.go"), "package main\nfunc main() {}\n")
	var buildOpts []runner.RunOptions
	rBuild := &stubRunner{runFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
		buildOpts = append(buildOpts, opts)
		if args[0] == "git" {
			return runner.CommandResult{Stdout: "v1.4.2\n"}, nil
		}
		return runner.CommandResult{}, nil
	}}
	if err := tasks.BuildBinaries(t.Context(), root, rBuild); err != nil {
		t.Fatalf("BuildBinaries: %v", err)
	}
	if len(rBuild.calls) != 3 {
		t.Fatalf("expected git describe + 2 go builds, got %v", rBuild.calls)
	}
	if !slices.Contains(buildOpts[0].UnsetEnv, "GIT_DIR") {
		t.Fatalf("BuildBinaries git describe must scrub LocalGitEnvVars, got %v", buildOpts[0].UnsetEnv)
	}
	if !slices.Contains(rBuild.calls[1], "dist/dot") || !slices.Contains(rBuild.calls[2], "dist/with-secret") {
		t.Fatalf("unexpected build outputs: %v", rBuild.calls[1:])
	}
	if buildOpts[1].Env["CGO_ENABLED"] != "0" || !slices.Contains(rBuild.calls[1], "-trimpath") {
		t.Fatalf("expected CGO_ENABLED=0 and -trimpath, got %v / %+v", rBuild.calls[1], buildOpts[1])
	}
	joinedFlags := strings.Join(rBuild.calls[1], " ")
	if !strings.Contains(joinedFlags, "dot-buildinfo/v1:1.4.2:") {
		t.Fatalf("missing version stamp in build args: %s", joinedFlags)
	}

	// BuildBinaries falls back to dev when git describe exits non-zero.
	rNoTag := &stubRunner{runFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
		if args[0] == "git" {
			return runner.CommandResult{ReturnCode: 128, Stderr: "no tags"}, nil
		}
		return runner.CommandResult{}, nil
	}}
	if err := tasks.BuildBinaries(t.Context(), root, rNoTag); err != nil {
		t.Fatalf("BuildBinaries fallback: %v", err)
	}
	if !strings.Contains(strings.Join(rNoTag.calls[1], " "), "dot-buildinfo/v1:dev:") {
		t.Fatalf("expected dev fallback stamp, got %v", rNoTag.calls[1])
	}

	// DeployBinaries installs both dist binaries atomically as 0755 and refuses overwriting symlinks.
	home := t.TempDir()
	writeSkillFile(t, filepath.Join(root, "dot/dist/dot"), "dot-bin")
	writeSkillFile(t, filepath.Join(root, "dot/dist/with-secret"), "ws-bin")
	if err := tasks.DeployBinaries(root, home); err != nil {
		t.Fatalf("DeployBinaries: %v", err)
	}
	for name, want := range map[string]string{"dot": "dot-bin", "with-secret": "ws-bin"} {
		dst := filepath.Join(home, ".local/bin", name)
		got, err := os.ReadFile(dst)
		if err != nil || string(got) != want {
			t.Fatalf("deployed %s = (%q, %v), want %q", name, got, err, want)
		}
		info, err := os.Stat(dst)
		if err != nil || info.Mode().Perm() != 0o755 {
			t.Fatalf("deployed %s mode = %v, want 0755", name, info.Mode().Perm())
		}
	}
	symHome := t.TempDir()
	symBin := filepath.Join(symHome, ".local/bin/dot")
	if err := os.MkdirAll(filepath.Dir(symBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/nonexistent/dot", symBin); err != nil {
		t.Fatal(err)
	}
	if err := tasks.DeployBinaries(root, symHome); err == nil {
		t.Fatal("DeployBinaries should refuse symlink destination")
	}

	if _, err := tasks.FindRootFrom(t.TempDir()); err == nil {
		t.Fatal("expected FindRootFrom to fail closed outside repository")
	}
}

func TestRepositorySkillFindingsValidatesSupagentSources(t *testing.T) {
	t.Parallel()

	makeRoot := func(name, content string) string {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "skills"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeSkillFile(t, filepath.Join(root, "dot_agents/AGENTS.md"), "# Persona\n")
		writeSkillFile(t, filepath.Join(root, "dot_agents/supagents", name), content)
		return root
	}

	okRoot := makeRoot("fmind-review-code.md", "---\nname: fmind-review-code\ndescription: Code reviewer.\n---\nReview code cleanly.\n## Output Contract\nSee https://example.com\n")
	if findings, _ := tasks.RepositorySkillFindings(okRoot); len(findings) != 0 {
		t.Fatalf("expected valid supagent source to pass, got:\n%s", strings.Join(findings, "\n"))
	}

	cases := []struct {
		name    string
		file    string
		content string
		want    string
	}{
		{
			name:    "bidi",
			file:    "fmind-review-code.md",
			content: "---\nname: fmind-review-code\ndescription: Code reviewer.\n---\nBad \u202e text.\n",
			want:    "bidirectional or invisible Unicode U+202E",
		},
		{
			name:    "unicode-tag",
			file:    "fmind-review-code.md",
			content: "---\nname: fmind-review-code\ndescription: Code reviewer.\n---\nHidden \U000e0061 text.\n",
			want:    "U+E0061",
		},
		{
			name:    "invisible-filler",
			file:    "fmind-review-code.md",
			content: "---\nname: fmind-review-code\ndescription: Code reviewer.\n---\nFiller \u3164 text.\n",
			want:    "U+3164",
		},
		{
			name:    "duplicate-key",
			file:    "fmind-review-code.md",
			content: "---\nname: fmind-review-code\nname: fmind-review-code\ndescription: Code reviewer.\n---\nBody.\n",
			want:    "invalid frontmatter",
		},
		{
			name:    "inline-url",
			file:    "fmind-review-code.md",
			content: "---\nname: fmind-review-code\ndescription: Code reviewer.\n---\nSee https://example.com now.\n",
			want:    "inline URL is forbidden",
		},
		{
			name:    "unknown-reviewer",
			file:    "fmind-review-code.md",
			content: "---\nname: fmind-review-code\ndescription: Code reviewer.\n---\nAsk fmind-review-ghost instead.\n",
			want:    "unknown reviewer supagent reference",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			findings, _ := tasks.RepositorySkillFindings(makeRoot(tc.file, tc.content))
			joined := strings.Join(findings, "\n")
			if !strings.Contains(joined, tc.want) {
				t.Fatalf("missing %q in findings:\n%s", tc.want, joined)
			}
		})
	}
}

func TestSingleFileGuideDirectoryAndVolatileFrontmatter(t *testing.T) {
	t.Parallel()

	// Single-file GUIDE.md directory fails; directory with sibling resource passes.
	root := t.TempDir()
	writeSkillFile(t, filepath.Join(root, "dot_agents/AGENTS.md"), "# Persona\n")
	writeSkillFile(t, filepath.Join(root, "skills/demo/SKILL.md"), "---\nname: demo\ndescription: \"Demo skill.\"\n---\n\n# Demo\n\n## Task guides\n\n<!-- guides:start -->\n\n- [multi](references/multi/GUIDE.md): Multi guide.\n- [solo](references/solo/GUIDE.md): Solo guide.\n\n<!-- guides:end -->\n")
	writeSkillFile(t, filepath.Join(root, "skills/demo/references/solo/GUIDE.md"), "---\nname: solo\ndescription: \"Solo guide.\"\n---\n\n# Solo\n")
	writeSkillFile(t, filepath.Join(root, "skills/demo/references/multi/GUIDE.md"), "---\nname: multi\ndescription: \"Multi guide.\"\n---\n\n# Multi\n\nSee [extra](references/extra.md).\n")
	writeSkillFile(t, filepath.Join(root, "skills/demo/references/multi/references/extra.md"), "# Extra\n")

	findings, _ := tasks.RepositorySkillFindings(root)
	joined := strings.Join(findings, "\n")
	if !strings.Contains(joined, "single-file guide directory must be flattened to references/solo.md") {
		t.Fatalf("expected solo guide flatten finding, got:\n%s", joined)
	}
	if strings.Contains(joined, "references/multi") {
		t.Fatalf("unexpected finding for multi guide:\n%s", joined)
	}

	// Volatile version pins rejected; durable standards allowed.
	badDescs := []string{
		"Use Python 3.15 tooling.",
		"Install pkg v1.2.3 now.",
		"Pin vulture==2.16 here.",
		"Run tool@1.17.0 directly.",
		"Release 2026.12.12 baseline.",
	}
	for _, desc := range badDescs {
		r := t.TempDir()
		writeSkillFile(t, filepath.Join(r, "dot_agents/AGENTS.md"), "# Persona\n")
		writeSkillFile(t, filepath.Join(r, "skills/demo/SKILL.md"), "---\nname: demo\ndescription: \""+desc+"\"\n---\n\n# Demo\n")
		f, _ := tasks.RepositorySkillFindings(r)
		if !strings.Contains(strings.Join(f, "\n"), "avoid volatile version pins in frontmatter description") {
			t.Fatalf("expected volatile version finding for %q, got:\n%s", desc, strings.Join(f, "\n"))
		}
	}
	goodDescs := []string{
		"Build OpenAPI 3.1 APIs with chi/v5.",
		"License MIT or CC-BY-4.0 repos.",
		"Audit WCAG 2.2 AA accessibility.",
	}
	for _, desc := range goodDescs {
		r := t.TempDir()
		writeSkillFile(t, filepath.Join(r, "dot_agents/AGENTS.md"), "# Persona\n")
		writeSkillFile(t, filepath.Join(r, "skills/demo/SKILL.md"), "---\nname: demo\ndescription: \""+desc+"\"\n---\n\n# Demo\n")
		f, _ := tasks.RepositorySkillFindings(r)
		if strings.Contains(strings.Join(f, "\n"), "volatile version pins") {
			t.Fatalf("unexpected volatile version finding for %q:\n%s", desc, strings.Join(f, "\n"))
		}
	}
}
