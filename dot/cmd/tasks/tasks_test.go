package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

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
	if err := runSkillContracts(root, true, &out, &errBuf); err != nil {
		t.Fatalf("sync failed: %v\n%s", err, errBuf.String())
	}
	findings, count := repositorySkillFindings(root)
	if count != 1 || len(findings) != 0 {
		t.Fatalf("count=%d findings=%v", count, findings)
	}

	// Unreachable file fails closed.
	writeSkillFile(t, filepath.Join(root, "skills/fixture/references/orphan.md"), "# Orphan\n")

	// Orphan dir without SKILL.md, symlink skill, bytecode/pycache, and duplicate skill name across catalogs.
	writeSkillFile(t, filepath.Join(root, "skills/orphan/notes.md"), "stray\n")
	writeSkillFile(t, filepath.Join(root, "skills/fixture/scripts/__pycache__/mod.cpython-315.pyc"), "\x00\x00")
	writeSkillFile(t, filepath.Join(root, "skills/fixture/scripts/stray.pyc"), "\x00\x00")
	writeSkillFile(t, filepath.Join(root, ".agents/skills/fixture/SKILL.md"), "---\nname: fixture\ndescription: Dup.\n---\n# Dup\n")
	if err := os.Symlink(filepath.Join(root, "skills/fixture"), filepath.Join(root, "skills/sym")); err != nil {
		t.Fatal(err)
	}

	bad, _ := repositorySkillFindings(root)
	joined := strings.Join(bad, "\n")
	for _, want := range []string{
		"not reachable",
		"no SKILL.md",
		"skills/fixture/scripts/__pycache__: compiled Python bytecode or __pycache__ is not allowed in skill package",
		"skills/fixture/scripts/stray.pyc: compiled Python bytecode or __pycache__ is not allowed in skill package",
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
	if err := runSkillContracts(nilRoot, true, &out, &errBuf); err == nil {
		t.Fatal("expected sync failure when GUIDE.md omits description")
	}
	afterNil, _ := os.ReadFile(nilSkill)
	if strings.Contains(string(afterNil), "<nil>") {
		t.Fatalf("sync wrote <nil> into SKILL.md:\n%s", afterNil)
	}
}

func TestSkillLineDensity(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeSkillFile(t, filepath.Join(root, "dot_agents/AGENTS.md"), "# Persona\n")
	longProse := strings.Repeat("word ", 46)
	longCode := strings.Repeat("x", 260)
	longTable := "| " + strings.Repeat("col ", 60) + " |"
	longLink := "- See [short label](https://example.com/" + strings.Repeat("path/", 45) + ") for details."
	writeSkillFile(t, filepath.Join(root, "skills/dense/SKILL.md"),
		"---\nname: dense\ndescription: Check prose density.\n---\n\n# Dense\n\n"+longProse+"\n")
	writeSkillFile(t, filepath.Join(root, "skills/clean/SKILL.md"),
		"---\nname: clean\ndescription: Allow code, tables, and long link targets.\n---\n\n# Clean\n\n"+
			longLink+"\n\n"+longTable+"\n\n```sh\n"+longCode+"\n```\n\nSee [dense ref](references/dense.md).\n")
	writeSkillFile(t, filepath.Join(root, "skills/clean/references/dense.md"),
		"# Dense Ref\n\n"+longProse+"\n")

	findings, _ := repositorySkillFindings(root)
	joined := strings.Join(findings, "\n")
	for _, want := range []string{
		"skills/dense/SKILL.md: line 8: prose line exceeds 220 characters",
		"skills/clean/references/dense.md: line 3: prose line exceeds 220 characters",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q in findings, got:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "skills/clean/SKILL.md:") {
		t.Fatalf("unexpected finding for clean SKILL.md:\n%s", joined)
	}
}

func TestMiseRefreshAndSidecarsAndThemePin(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	raw := `[{"sidecars":[{"path":"locks/py/abc"}]}]`
	sidecars, err := parseMiseSidecars(raw, tmp)
	if err != nil || len(sidecars) != 1 || sidecars[0] != "locks/py/abc" {
		t.Fatalf("parseMiseSidecars = (%v, %v)", sidecars, err)
	}
	if _, err := parseMiseSidecars(`[{"sidecars":[{"path":"../escape"}]}]`, tmp); err == nil {
		t.Fatal("expected escape rejection")
	}

	revA := strings.Repeat("a", 40)
	revB := strings.Repeat("b", 40)
	tmpl := "{{ $rev := \"" + revA + "\" }}\n" +
		"[\".agents\"]\n    url = \"https://github.com/fmind/theme/archive/{{ $rev }}.tar.gz\"\n    checksum.sha256 = \"" + strings.Repeat("1", 64) + "\"\n"
	fakeArch := strings.Repeat("2", 64)
	pinned, err := pinTheme(tmpl, revB, func(string) (string, error) { return fakeArch, nil })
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
	// checkShellYAML splits ~/.bashrc vs POSIX sh targets and avoids collisions across OS entries sharing a target.
	writeSkillFile(t, filepath.Join(root, "configs/shell.yaml"),
		"- target: \"~/.profile\"\n  os: linux\n  blocks:\n    - name: a_linux\n      position: top\n      body: \"export A=1\\n\"\n"+
			"- target: \"~/.profile\"\n  os: darwin\n  blocks:\n    - name: a_darwin\n      position: top\n      body: \"export A=2\\n\"\n"+
			"- target: \"~/.bashrc\"\n  blocks:\n    - name: b_bash\n      position: bottom\n      body: \"export B=2\\n\"\n")
	r := &testkit.FakeRunner{}
	if err := checkShellYAML(t.Context(), root, r); err != nil {
		t.Fatal(err)
	}
	calls := r.Calls()
	if len(calls) != 3 || !slices.Contains(calls[0].Args, "--shell=sh") || !slices.Contains(calls[1].Args, "--shell=sh") || slices.Contains(calls[2].Args, "--shell=sh") {
		t.Fatalf("unexpected shellcheck calls: %v", calls)
	}
	if calls[0].Args[len(calls[0].Args)-1] == calls[1].Args[len(calls[1].Args)-1] {
		t.Fatalf("OS-scoped shell.yaml entries collided on temp filename: %v", calls)
	}

	// checkMiseAudit: clean, unfixed warn, fixable fail, invalid JSON, unexpected exit code.
	var errBuf bytes.Buffer
	rClean := &testkit.FakeRunner{RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{Stdout: `{"vulnerabilities":[]}`}, nil
	}}
	if err := checkMiseAudit(t.Context(), root, rClean, &errBuf); err != nil {
		t.Fatal(err)
	}

	rUnfixed := &testkit.FakeRunner{RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{ReturnCode: 1, Stdout: `{"vulnerabilities":[{"tool":"foo","version":"1.0","id":"CVE-1","fixed":[]}]}`}, nil
	}}
	if err := checkMiseAudit(t.Context(), root, rUnfixed, &errBuf); err != nil {
		t.Fatalf("unfixed advisory should only warn, got %v", err)
	}
	if !strings.Contains(errBuf.String(), "warn:") {
		t.Fatalf("expected warn output, got %q", errBuf.String())
	}

	errBuf.Reset()
	rFixed := &testkit.FakeRunner{RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{ReturnCode: 1, Stdout: `{"vulnerabilities":[{"tool":"foo","version":"1.0","id":"CVE-2","fixed":["1.1"]}]}`}, nil
	}}
	if err := checkMiseAudit(t.Context(), root, rFixed, &errBuf); err == nil || !strings.Contains(errBuf.String(), "fail:") {
		t.Fatalf("expected fixable failure, got err=%v stderr=%q", err, errBuf.String())
	}

	errBuf.Reset()
	rFixedStr := &testkit.FakeRunner{RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{ReturnCode: 1, Stdout: `{"vulnerabilities":[{"tool":"foo","version":"1.0","id":"CVE-3","fixed":"1.2.3"}]}`}, nil
	}}
	if err := checkMiseAudit(t.Context(), root, rFixedStr, &errBuf); err == nil || !strings.Contains(errBuf.String(), "fail:") {
		t.Fatalf("expected string fixed failure, got err=%v stderr=%q", err, errBuf.String())
	}

	// Global target stages dot_config/mise in an isolated ExactEnv directory with MISE_LOCKED=1.
	writeSkillFile(t, filepath.Join(root, "dot_config/mise/config.toml"), "[tools]\n")
	writeSkillFile(t, filepath.Join(root, "dot_config/mise/mise.lock"), "[tools]\n")
	var mu sync.Mutex
	var globalOpts []runner.RunOptions
	rGlobal := &testkit.FakeRunner{RunFn: func(_ []string, opts runner.RunOptions) (runner.CommandResult, error) {
		mu.Lock()
		globalOpts = append(globalOpts, opts)
		mu.Unlock()
		return runner.CommandResult{Stdout: `{"vulnerabilities":[]}`}, nil
	}}
	if err := checkMiseAudit(t.Context(), root, rGlobal, &errBuf); err != nil {
		t.Fatalf("global mise audit failed: %v", err)
	}
	hasIsolated := slices.ContainsFunc(globalOpts, func(opts runner.RunOptions) bool {
		return opts.ExactEnv && opts.Dir != "" && opts.Env["MISE_LOCKED"] == "1"
	})
	if len(globalOpts) != 2 || !hasIsolated {
		t.Fatalf("global mise audit lacked isolation: %+v", globalOpts)
	}

	rBadJSON := &testkit.FakeRunner{RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{Stdout: "{bad"}, nil
	}}
	if err := checkMiseAudit(t.Context(), root, rBadJSON, &errBuf); err == nil {
		t.Fatal("expected invalid JSON failure")
	}

	rExit1Err := &testkit.FakeRunner{RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{ReturnCode: 1, Stderr: "Error: OSV API rate limited\n"}, nil
	}}
	if err := checkMiseAudit(t.Context(), root, rExit1Err, &errBuf); err == nil ||
		!strings.Contains(err.Error(), "exit 1") ||
		!strings.Contains(err.Error(), "OSV API rate limited") ||
		strings.Contains(err.Error(), "invalid JSON") {
		t.Fatalf("expected exit 1 failure preserving stderr without invalid JSON, got %v", err)
	}

	rExit2 := &testkit.FakeRunner{RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{ReturnCode: 2, Stderr: "broken"}, nil
	}}
	if err := checkMiseAudit(t.Context(), root, rExit2, &errBuf); err == nil || !strings.Contains(err.Error(), "broken") {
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

	r := &testkit.FakeRunner{}
	if err := checkMiseGlobal(t.Context(), root, r); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([][]string{{"mise", "lock", "--global", "--check"}}, [][]string{r.Calls()[0].Args}); diff != "" {
		t.Fatalf("mise calls mismatch (-want +got):\n%s", diff)
	}

	// Add orphan lock graph directory and orphan tool in mise.lock.
	writeSkillFile(t, filepath.Join(miseDir, "exact_locks/py/orphan/uv.lock"), "stale\n")
	writeSkillFile(t, filepath.Join(miseDir, "mise.lock"),
		"[tools]\npython = [{ version = \"3.15.0\" }]\nretired = [{ version = \"0.1\" }]\n\"pypi:demo\" = [{ version = \"1.0\", options = { python = \"3.15\" } }]\n")
	err := validateMiseLock(miseDir, "config.toml", true)
	if err == nil || !strings.Contains(err.Error(), "retired") || !strings.Contains(err.Error(), "orphan") {
		t.Fatalf("expected orphan tool and sidecar error, got %v", err)
	}

	if msg, err := undeclaredMiseTools(root, []string{"missing"}); err != nil || !strings.Contains(msg, "missing") {
		t.Fatalf("undeclaredMiseTools = (%q, %v)", msg, err)
	}
	if err := refreshMiseLock(t.Context(), root, r, true, []string{"python"}); err == nil {
		t.Fatal("expected conflict error when both bump and tools are set")
	}
	if err := refreshMiseLock(t.Context(), root, r, false, []string{"missing"}); err == nil {
		t.Fatal("expected error for undeclared tool")
	}

	// End-to-end refreshMiseLock stages source, syncs sidecars back, and prunes stale sidecars.
	rPublish := &testkit.FakeRunner{RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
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
	if err := refreshMiseLock(t.Context(), root, rPublish, false, nil); err != nil {
		t.Fatalf("refreshMiseLock publish failed: %v", err)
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

func TestBuildAndDeployBinary(t *testing.T) {
	t.Parallel()

	// buildBinary derives version from git describe (falling back to dev), stamps ldflags, and builds dot.
	root := t.TempDir()
	writeSkillFile(t, filepath.Join(root, "dot/go.mod"), "module github.com/fmind/dot/dot\n\ngo 1.27\n")
	writeSkillFile(t, filepath.Join(root, "dot/main.go"), "package main\nfunc main() {}\n")
	var buildOpts []runner.RunOptions
	rBuild := &testkit.FakeRunner{RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
		buildOpts = append(buildOpts, opts)
		if args[0] == "git" {
			return runner.CommandResult{Stdout: "v1.4.2\n"}, nil
		}
		return runner.CommandResult{}, nil
	}}
	if err := buildBinary(t.Context(), root, rBuild); err != nil {
		t.Fatalf("buildBinary: %v", err)
	}
	buildCalls := rBuild.Calls()
	if len(buildCalls) != 2 {
		t.Fatalf("expected git describe + 1 go build, got %v", buildCalls)
	}
	if !slices.Contains(buildOpts[0].UnsetEnv, "GIT_DIR") {
		t.Fatalf("buildBinary git describe must scrub LocalGitEnvVars, got %v", buildOpts[0].UnsetEnv)
	}
	if !slices.Contains(buildCalls[1].Args, "dist/dot") {
		t.Fatalf("unexpected build outputs: %v", buildCalls[1:])
	}
	if buildOpts[1].Env["CGO_ENABLED"] != "0" || !slices.Contains(buildCalls[1].Args, "-trimpath") {
		t.Fatalf("expected CGO_ENABLED=0 and -trimpath, got %v / %+v", buildCalls[1].Args, buildOpts[1])
	}
	joinedFlags := strings.Join(buildCalls[1].Args, " ")
	if !strings.Contains(joinedFlags, "internal/buildinfo.Version=1.4.2") {
		t.Fatalf("missing version flag in build args: %s", joinedFlags)
	}

	// buildBinary falls back to dev when git describe exits non-zero.
	rNoTag := &testkit.FakeRunner{RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
		if args[0] == "git" {
			return runner.CommandResult{ReturnCode: 128, Stderr: "no tags"}, nil
		}
		return runner.CommandResult{}, nil
	}}
	if err := buildBinary(t.Context(), root, rNoTag); err != nil {
		t.Fatalf("buildBinary fallback: %v", err)
	}
	if !strings.Contains(strings.Join(rNoTag.Calls()[1].Args, " "), "internal/buildinfo.Version=dev") {
		t.Fatalf("expected dev fallback flag, got %v", rNoTag.Calls()[1].Args)
	}

	// deployBinary installs the dist dot binary atomically as 0755 and refuses overwriting symlinks.
	home := t.TempDir()
	writeSkillFile(t, filepath.Join(root, "dot/dist/dot"), "dot-bin")
	if err := deployBinary(root, home); err != nil {
		t.Fatalf("deployBinary: %v", err)
	}
	dst := filepath.Join(home, ".local/bin/dot")
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "dot-bin" {
		t.Fatalf("deployed dot = (%q, %v), want %q", got, err, "dot-bin")
	}
	info, err := os.Stat(dst)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("deployed dot mode = %v, want 0755", info.Mode().Perm())
	}
	symHome := t.TempDir()
	symBin := filepath.Join(symHome, ".local/bin/dot")
	if err := os.MkdirAll(filepath.Dir(symBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/nonexistent/dot", symBin); err != nil {
		t.Fatal(err)
	}
	if err := deployBinary(root, symHome); err == nil {
		t.Fatal("deployBinary should refuse symlink destination")
	}

	if _, err := findRootFrom(t.TempDir()); err == nil {
		t.Fatal("expected findRootFrom to fail closed outside repository")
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

	okRoot := makeRoot("fmind-review-code.md", "---\nname: fmind-review-code\ndescription: Code reviewer.\n---\nReview code cleanly.\n## Output Contract\nStay read-only.\n")
	if findings, _ := repositorySkillFindings(okRoot); len(findings) != 0 {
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
			name:    "inline-url-output-contract",
			file:    "fmind-review-code.md",
			content: "---\nname: fmind-review-code\ndescription: Code reviewer.\n---\nClean.\n## Output Contract\nSee https://example.com\n",
			want:    "inline URL is forbidden",
		},
		{
			name:    "unknown-reviewer",
			file:    "fmind-review-code.md",
			content: "---\nname: fmind-review-code\ndescription: Code reviewer.\n---\nAsk fmind-review-ghost instead.\n",
			want:    "unknown reviewer supagent reference",
		},
		{
			name:    "base-unknown-reviewer",
			file:    "_reviewer_base.md",
			content: "---\nAGY:\n  model: flash\n---\nAsk fmind-review-ghost instead.\n",
			want:    "unknown reviewer supagent reference",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			findings, _ := repositorySkillFindings(makeRoot(tc.file, tc.content))
			joined := strings.Join(findings, "\n")
			if !strings.Contains(joined, tc.want) {
				t.Fatalf("missing %q in findings:\n%s", tc.want, joined)
			}
		})
	}
}

func TestSingleFileGuideDirectoryAndVolatileFrontmatter(t *testing.T) {
	t.Parallel()

	// Single-file GUIDE.md directory fails, while a directory with a sibling resource passes.
	root := t.TempDir()
	writeSkillFile(t, filepath.Join(root, "dot_agents/AGENTS.md"), "# Persona\n")
	writeSkillFile(t, filepath.Join(root, "skills/demo/SKILL.md"), "---\nname: demo\ndescription: \"Demo skill.\"\n---\n\n# Demo\n\n## Task guides\n\n<!-- guides:start -->\n\n- [multi](references/multi/GUIDE.md): Multi guide.\n- [solo](references/solo/GUIDE.md): Solo guide.\n\n<!-- guides:end -->\n")
	writeSkillFile(t, filepath.Join(root, "skills/demo/references/solo/GUIDE.md"), "---\nname: solo\ndescription: \"Solo guide.\"\n---\n\n# Solo\n")
	writeSkillFile(t, filepath.Join(root, "skills/demo/references/multi/GUIDE.md"), "---\nname: multi\ndescription: \"Multi guide.\"\n---\n\n# Multi\n\nSee [extra](extra.md).\n")
	writeSkillFile(t, filepath.Join(root, "skills/demo/references/multi/extra.md"), "# Extra\n")

	findings, _ := repositorySkillFindings(root)
	joined := strings.Join(findings, "\n")
	if !strings.Contains(joined, "single-file guide directory must be flattened to references/solo.md") {
		t.Fatalf("expected solo guide flatten finding, got:\n%s", joined)
	}
	if strings.Contains(joined, "references/multi") {
		t.Fatalf("unexpected finding for multi guide:\n%s", joined)
	}

	// Reject nested references/<guide>/references/, misplaced indexed guides, and empty directories.
	badLayout := t.TempDir()
	writeSkillFile(t, filepath.Join(badLayout, "dot_agents/AGENTS.md"), "# Persona\n")
	writeSkillFile(t, filepath.Join(badLayout, "skills/demo/SKILL.md"), "---\nname: demo\ndescription: \"Demo skill.\"\n---\n\n# Demo\n\n<!-- guides:start -->\n\n- [multi](references/multi/GUIDE.md): Multi.\n- [other](references/sub/other.md): Misplaced.\n\n<!-- guides:end -->\n")
	writeSkillFile(t, filepath.Join(badLayout, "skills/demo/references/multi/GUIDE.md"), "---\nname: multi\ndescription: \"Multi.\"\n---\n\nSee [nested](references/deep.md).\n")
	writeSkillFile(t, filepath.Join(badLayout, "skills/demo/references/multi/references/deep.md"), "# Deep\n")
	writeSkillFile(t, filepath.Join(badLayout, "skills/demo/references/sub/other.md"), "---\nname: other\ndescription: \"Misplaced.\"\n---\n\n# Other\n")
	if err := os.MkdirAll(filepath.Join(badLayout, "skills/demo/references/empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	layoutFindings, _ := repositorySkillFindings(badLayout)
	layoutJoined := strings.Join(layoutFindings, "\n")
	for _, want := range []string{
		"nested references/ directory is forbidden",
		"indexed guide must live at references/<name>.md or references/<name>/GUIDE.md",
		"empty directory is not allowed in skill package",
	} {
		if !strings.Contains(layoutJoined, want) {
			t.Fatalf("missing %q in layout findings:\n%s", want, layoutJoined)
		}
	}

	// Volatile version pins are rejected and durable standards are allowed.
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
		f, _ := repositorySkillFindings(r)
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
		f, _ := repositorySkillFindings(r)
		if strings.Contains(strings.Join(f, "\n"), "volatile version pins") {
			t.Fatalf("unexpected volatile version finding for %q:\n%s", desc, strings.Join(f, "\n"))
		}
	}
}

func TestVolatileBodyVersionFindings(t *testing.T) {
	t.Parallel()

	badCases := []struct {
		name string
		body string
		want string
	}{
		{"pip-pin", "Install `google-antigravity==0.1.24` first.\n", "==0.1.24"},
		{"npm-pin", "Run `skills@1.2.3` in CI.\n", "@1.2.3"},
		{"patch-semver", "Older `dash 0.5.12` breaks silently.\n", "0.5.12"},
		{"calver", "Matches `2026.12.12` baseline.\n", "2026.12.12"},
		{"gemini-model", "Default to `gemini-2.5-pro` here.\n", "gemini-2.5-pro"},
		{"claude-model", "Route to `claude-3.7-sonnet` for drafts.\n", "claude-3.7-sonnet"},
		{"gpt-model", "Compare with `gpt-4o` latency.\n", "gpt-4o"},
		{"dollar-price", "Costs roughly $0.075/1M tokens.\n", "$0.075/1M"},
	}
	for _, tc := range badCases {
		t.Run("reject-"+tc.name, func(t *testing.T) {
			t.Parallel()
			r := t.TempDir()
			writeSkillFile(t, filepath.Join(r, "dot_agents/AGENTS.md"), "# Persona\n")
			writeSkillFile(t, filepath.Join(r, "skills/demo/SKILL.md"), "---\nname: demo\ndescription: \"Demo skill.\"\n---\n\n# Demo\n\n"+tc.body)
			writeSkillFile(t, filepath.Join(r, "skills/demo/references/notes.md"), "# Notes\n\n"+tc.body)
			f, _ := repositorySkillFindings(r)
			joined := strings.Join(f, "\n")
			if !strings.Contains(joined, "SKILL.md") || !strings.Contains(joined, "references/notes.md") || !strings.Contains(joined, tc.want) {
				t.Fatalf("expected volatile body finding for %q in SKILL.md and references/notes.md, got:\n%s", tc.want, joined)
			}
		})
	}

	goodBody := strings.Join([]string{
		"Start untagged repos at `v0.1.0` and major bumps at `v2.0.0`.",
		"Bind dev servers to `127.0.0.1` on port `8080`.",
		"Read [docs](https://example.com/releases/v1.2.3/notes) or https://example.com/pkg@2.3.4.",
		"```bash",
		"npx --yes tool@1.2.3 --model gemini-2.5-pro # $0.50/1M",
		"pip install pkg==0.1.24",
		"```",
	}, "\n") + "\n"
	r := t.TempDir()
	writeSkillFile(t, filepath.Join(r, "dot_agents/AGENTS.md"), "# Persona\n")
	writeSkillFile(t, filepath.Join(r, "skills/demo/SKILL.md"), "---\nname: demo\ndescription: \"Demo skill.\"\n---\n\n# Demo\n\n"+goodBody+"See [notes](references/notes.md).\n")
	writeSkillFile(t, filepath.Join(r, "skills/demo/references/notes.md"), "# Notes\n\n"+goodBody)
	f, _ := repositorySkillFindings(r)
	if strings.Contains(strings.Join(f, "\n"), "avoid volatile version") {
		t.Fatalf("unexpected volatile body finding on allowed content:\n%s", strings.Join(f, "\n"))
	}
}

func TestSkillRelativePathReferencesAndResourceValidation(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeSkillFile(t, filepath.Join(root, "dot_agents/AGENTS.md"), "# Persona\n")
	skillBody := strings.Join([]string{
		"---",
		"name: demo",
		`description: "Demo skill."`,
		"---",
		"",
		"# Demo",
		"",
		"Run `scripts/helper.py` now.",
		"Run `./scripts/dotrel.py` now.",
		"Ignore myscripts/orphan.py and scripts/orphan.py2.",
		"See [ref-a] and [ref-b].",
		"",
		"[ref-a]: references/a.md",
		"[ref-b]: <references/b.md>",
		"",
		"Ignore foo/scripts/retry.py then run scripts/retry.py",
	}, "\n")
	writeSkillFile(t, filepath.Join(root, "skills/demo/SKILL.md"), skillBody)
	for _, rel := range []string{
		"scripts/helper.py",
		"scripts/dotrel.py",
		"scripts/retry.py",
		"scripts/orphan.py",
		"references/a.md",
		"references/b.md",
		"misc/extra.txt",
		"references/sub/SKILL.md",
	} {
		writeSkillFile(t, filepath.Join(root, "skills/demo", rel), "# content\n")
	}
	execFile := filepath.Join(root, "skills/demo/references/tool.sh")
	writeSkillFile(t, execFile, "#!/bin/sh\necho hi\n")
	if err := os.Chmod(execFile, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "dot_agents/AGENTS.md"), filepath.Join(root, "skills/demo/references/link.md")); err != nil {
		t.Fatal(err)
	}

	findings, _ := repositorySkillFindings(root)
	joined := strings.Join(findings, "\n")

	for _, want := range []string{
		"scripts/orphan.py",
		"symbolic link",
		"unsupported package path",
		"nested SKILL.md enters host discovery",
		"executable outside scripts/",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in findings:\n%s", want, joined)
		}
	}
	for _, reachable := range []string{
		"scripts/helper.py",
		"scripts/dotrel.py",
		"scripts/retry.py",
		"references/a.md",
		"references/b.md",
	} {
		if strings.Contains(joined, reachable) {
			t.Fatalf("expected %s to be reachable, got findings:\n%s", reachable, joined)
		}
	}
}

func TestCheckTofuValidate(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dirs := []string{
		"skills/infra/references/opentofu/templates",
		"skills/gcloud/references/observability-sre/templates",
		"skills/gcloud/references/data-resilience/templates",
		"skills/gcloud/references/networking-edge/templates",
	}
	for i, rel := range dirs {
		writeSkillFile(t, filepath.Join(root, rel, "main.tf"), "# template\n")
		if i == 0 {
			writeSkillFile(t, filepath.Join(root, rel, "versions.tf"), "terraform {}\n")
			writeSkillFile(t, filepath.Join(root, rel, ".terraform.lock.hcl"), "# lock\n")
			writeSkillFile(t, filepath.Join(root, rel, "main.tftest.hcl"), "run \"ok\" {}\n")
		}
	}

	var seenInit, seenValidate, seenTest, stagedLocks, stagedTests int
	var generatedStubs int
	fr := &testkit.FakeRunner{
		RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
			if len(args) < 3 || args[0] != "tofu" || !strings.HasPrefix(args[1], "-chdir=") || opts.Dir != root {
				t.Fatalf("unexpected tofu call: args=%v dir=%q (want root %q)", args, opts.Dir, root)
			}
			stage := strings.TrimPrefix(args[1], "-chdir=")
			rest := args[2:]
			if slices.Equal(rest, []string{"init", "-backend=false", "-input=false", "-lockfile=readonly", "-no-color"}) {
				seenInit++
				if _, err := os.Stat(filepath.Join(stage, ".terraform.lock.hcl")); err == nil {
					stagedLocks++
				}
				if _, err := os.Stat(filepath.Join(stage, "providers.tf")); err == nil {
					generatedStubs++
				}
				if _, err := os.Stat(filepath.Join(stage, "tests/main.tftest.hcl")); err == nil {
					stagedTests++
				}
			} else if slices.Equal(rest, []string{"validate", "-no-color"}) {
				seenValidate++
			} else if slices.Equal(rest, []string{"test", "-no-color"}) {
				seenTest++
			}
			return runner.CommandResult{}, nil
		},
	}
	if err := checkTofuValidate(t.Context(), root, fr); err != nil {
		t.Fatalf("checkTofuValidate failed: %v", err)
	}
	if seenInit != 4 || seenValidate != 4 || seenTest != 1 || stagedLocks != 4 || stagedTests != 1 || generatedStubs != 3 {
		t.Fatalf("unexpected tofu invocations: init=%d validate=%d test=%d locks=%d tests=%d stubs=%d (want 4, 4, 1, 4, 1, 3)", seenInit, seenValidate, seenTest, stagedLocks, stagedTests, generatedStubs)
	}

	// Missing .terraform.lock.hcl fails closed.
	missingLockRoot := t.TempDir()
	writeSkillFile(t, filepath.Join(missingLockRoot, dirs[0], "main.tf"), "# template\n")
	if err := checkTofuValidate(t.Context(), missingLockRoot, fr); err == nil || !strings.Contains(err.Error(), ".terraform.lock.hcl") {
		t.Fatalf("expected missing lockfile error, got %v", err)
	}

	// Failure on validate propagates error.
	frFail := &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if slices.Contains(args, "validate") {
				return runner.CommandResult{ReturnCode: 1}, errors.New("exit status 1")
			}
			return runner.CommandResult{}, nil
		},
	}
	if err := checkTofuValidate(t.Context(), root, frFail); err == nil || !strings.Contains(err.Error(), "tofu validate failed") {
		t.Fatalf("expected validate failure, got %v", err)
	}
}

func TestSupagentCompiledSizeAndHostToolLeak(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeSkillFile(t, filepath.Join(root, "dot_agents/supagents/_base.md"), "---\nAGY:\n  model: flash\n---\n{{BODY}}\n\n## Output Contract\n"+strings.Repeat("x", 6500)+"\n")
	writeSkillFile(t, filepath.Join(root, "dot_agents/supagents/fmind-review-big.md"), "---\nextends: _base\nname: fmind-review-big\ndescription: Test oversized compiled body.\n---\n"+strings.Repeat("y", 600)+"\n")
	writeSkillFile(t, filepath.Join(root, "dot_agents/supagents/fmind-review-leak.md"), "---\nname: fmind-review-leak\ndescription: Test host tool leak.\n---\nNever call send_input or read_file directly.\n")
	writeSkillFile(t, filepath.Join(root, "dot_agents/supagents/fmind-review-both.md"), "---\nextends: _base\nname: fmind-review-both\ndescription: Oversized plus leak.\n---\nCall read_file. "+strings.Repeat("z", 600)+"\n")
	findings := supagentSourceFindings(root, map[string]struct{}{"fmind-review-big": {}, "fmind-review-leak": {}, "fmind-review-both": {}})
	joined := strings.Join(findings, "\n")
	if !strings.Contains(joined, "compiled body is") || !strings.Contains(joined, "must be below 7000") {
		t.Fatalf("expected compiled body size finding, got:\n%s", joined)
	}
	if !strings.Contains(joined, "fmind-review-both.md: compiled body is") {
		t.Fatalf("expected compiled size check even after prior finding, got:\n%s", joined)
	}
	if !strings.Contains(joined, "host-specific tool name \"send_input\"") || !strings.Contains(joined, "host-specific tool name \"read_file\"") {
		t.Fatalf("expected host tool leak findings, got:\n%s", joined)
	}
}
