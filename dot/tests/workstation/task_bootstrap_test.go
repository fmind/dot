package workstation_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/testkit"
)

const taskBootstrapTimeout = 60 * time.Second

func recordTaskEvent(event string) {
	f, err := os.OpenFile(os.Getenv("TASK_LOG"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	_, _ = f.WriteString(event + "\n")
}

func execStub(bin string, args []string) int {
	if err := syscall.Exec(bin, args, os.Environ()); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 127
	}
	return 0
}

func stubTaskMise(invokedPath, home string, args []string) int {
	ignored := os.Getenv("MISE_IGNORED_CONFIG_PATHS")
	if len(args) > 0 && args[0] == "prune" {
		recordTaskEvent("prune")
		return 0
	}
	if len(args) > 0 && args[0] == "reshim" {
		if ignored != "" {
			_, _ = fmt.Fprintln(os.Stderr, "reshim inherited MISE_IGNORED_CONFIG_PATHS")
			return 45
		}
		recordTaskEvent("reshim")
		return 0
	}
	if slices.Contains(args, "install") && slices.Contains(args, "--locked") {
		if slices.Contains(args, "-C") {
			if ignored != "" {
				_, _ = fmt.Fprintln(os.Stderr, "global-install inherited MISE_IGNORED_CONFIG_PATHS")
				return 46
			}
			recordTaskEvent("global-install")
			if os.Getenv("FAIL_STEP") == "global-install" {
				return 42
			}
			miseData := os.Getenv("MISE_DATA_DIR")
			if miseData == "" {
				miseData = filepath.Join(home, ".local/share/mise")
			}
			targetBin := invokedPath
			if resolved, err := filepath.EvalSymlinks(invokedPath); err == nil {
				targetBin = resolved
			}
			for _, shim := range []string{"bat", "supagents"} {
				p := filepath.Join(miseData, "shims", shim)
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					return 1
				}
				if _, err := os.Lstat(p); err != nil {
					_ = os.Symlink(targetBin, p)
				}
			}
		} else {
			if ignored == "" {
				_, _ = fmt.Fprintln(os.Stderr, "repository-install missing MISE_IGNORED_CONFIG_PATHS")
				return 47
			}
			recordTaskEvent("repository-install")
		}
		return 0
	}
	realMise := os.Getenv("REAL_MISE")
	return execStub(realMise, append([]string{realMise}, args...))
}

func stubTaskTool(invokedPath string, args []string) int {
	home, err := os.UserHomeDir()
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	tool := filepath.Base(invokedPath)
	switch tool {
	case "mise":
		return stubTaskMise(invokedPath, home, args)
	case "chezmoi":
		if !slices.Contains(args, "scripts") && os.Getenv("MISE_IGNORED_CONFIG_PATHS") != "" {
			_, _ = fmt.Fprintln(os.Stderr, "chezmoi apply inherited MISE_IGNORED_CONFIG_PATHS")
			return 48
		}
		if slices.Contains(args, "scripts") {
			recordTaskEvent("seed")
		} else {
			recordTaskEvent("apply")
		}
		realChezmoi := os.Getenv("REAL_CHEZMOI")
		czArgs := append([]string{
			realChezmoi,
			"--source", os.Getenv("TASK_SOURCE"),
			"--destination", home,
			"--config", os.Getenv("TASK_CONFIG"),
			"--persistent-state", filepath.Join(home, "chezmoi-state.boltdb"),
		}, args...)
		return execStub(realChezmoi, czArgs)
	case "bat":
		cache := filepath.Join(home, ".cache/bat")
		switch {
		case slices.Equal(args, []string{"--cache-dir"}):
			fmt.Println(cache)
		case slices.Equal(args, []string{"--version"}):
			fmt.Println("bat fixture")
		case slices.Equal(args, []string{"cache", "--build"}):
			if err := os.MkdirAll(cache, 0o755); err != nil {
				return 1
			}
			recordTaskEvent("theme-cache")
		default:
			return 43
		}
	case "supagents":
		switch {
		case slices.Equal(args, []string{"--version"}):
			ver := os.Getenv("SUPAGENTS_VERSION")
			if ver == "" {
				ver = "supagents version 4.0.0"
			}
			fmt.Println(ver)
		case len(args) > 0 && args[0] == "build":
			for _, rel := range []string{
				".gemini/config/agents/fmind-review-code.md",
				".copilot/agents/fmind-review-code.agent.md",
				".pi/agent/agents/fmind-review-code.md",
			} {
				out := filepath.Join(home, rel)
				if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
					return 1
				}
				if err := os.WriteFile(out, []byte("---\nname: fmind-review-code\n---\n"), 0o600); err != nil {
					return 1
				}
			}
			recordTaskEvent("supagents-build")
		case len(args) > 0 && args[0] == "clean":
			if !slices.Contains(args, "--no-input") {
				return 44
			}
			recordTaskEvent("supagents-clean")
		default:
			return 43
		}
	case "dot":
		recordTaskEvent("dot " + strings.Join(args, " "))
		return execStub(os.Getenv("DOT_BINARY"), append([]string{"dot"}, args...))
	case "lefthook":
		recordTaskEvent("hooks")
	case "nvim":
		if os.Getenv("MISE_IGNORED_CONFIG_PATHS") != "" {
			_, _ = fmt.Fprintln(os.Stderr, "nvim inherited MISE_IGNORED_CONFIG_PATHS")
			return 49
		}
		recordTaskEvent("vim")
	default:
		if slices.Equal(args, []string{"deploy"}) {
			recordTaskEvent("deploy")
			if os.Getenv("FAIL_STEP") == "deploy" {
				return 42
			}
			dot := filepath.Join(home, ".local/bin/dot")
			if err := os.MkdirAll(filepath.Dir(dot), 0o755); err != nil {
				return 1
			}
			_ = os.Remove(dot)
			targetBin := invokedPath
			if resolved, err := filepath.EvalSymlinks(invokedPath); err == nil {
				targetBin = resolved
			}
			if err := os.Symlink(targetBin, dot); err != nil {
				return 1
			}
			return 0
		}
		recordTaskEvent(strings.Join(args, " "))
	}
	return 0
}

func runTaskBootstrap(tb testing.TB, task string, oldDot bool, failStep string, repeat bool) (testkit.Result, string, []string) {
	tb.Helper()
	root := testkit.RepoRoot(tb)
	dot := testkit.DotBinary(tb)
	realMise := testkit.RequireNativeBinary(tb, "mise")
	realChezmoi := testkit.RequireNativeBinary(tb, "chezmoi")

	tmp := testkit.RealTempDir(tb)
	home := filepath.Join(tmp, "home with spaces")
	source := filepath.Join(home, "source")
	binDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(source, 0o755); err != nil {
		tb.Fatal(err)
	}
	tool := testkit.WriteStub(tb, filepath.Join(binDir, "fixture-tool"), "task-tool")
	for _, name := range []string{"mise", "chezmoi", "go", "lefthook", "nvim"} {
		if err := os.Symlink(tool, filepath.Join(binDir, name)); err != nil {
			tb.Fatal(err)
		}
	}

	cfg := testkit.ReadTOMLMap(tb, filepath.Join(root, "mise.toml"))
	subset := map[string]any{
		"settings": map[string]any{
			"task": map[string]any{"run_auto_install": false},
		},
		"vars": cfg["vars"],
		"env":  cfg["env"],
	}
	tasksOut := make(map[string]any)
	srcTasks, _ := cfg["tasks"].(map[string]any)
	for _, name := range []string{"full", "install", "apply"} {
		tasksOut[name] = srcTasks[name]
	}
	for _, name := range []string{"completions", "deploy"} {
		tasksOut[name] = map[string]any{"run": "fixture-tool " + name}
	}
	subset["tasks"] = tasksOut
	encoded, err := toml.Marshal(subset)
	if err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "mise.toml"), encoded, 0o600); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, ".chezmoiignore"), []byte("configs\nmise.toml\n"), 0o600); err != nil {
		tb.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(source, "configs"), 0o755); err != nil {
		tb.Fatal(err)
	}
	agyCfg, err := json.Marshal(map[string]any{
		"target":  "~/.gemini/antigravity-cli/settings.json",
		"managed": map[string]any{"editorMode": "vim"},
	})
	if err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "configs/antigravity-settings.json"), append(agyCfg, '\n'), 0o600); err != nil {
		tb.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(source, "dot_agents/supagents"), 0o755); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "dot_agents/supagents/fmind-review-code.md"), []byte("---\nname: fmind-review-code\n---\n"), 0o600); err != nil {
		tb.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(source, "dot_config/mise"), 0o755); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "dot_config/mise/config.toml"), []byte("[tools]\n"), 0o600); err != nil {
		tb.Fatal(err)
	}
	themeTarget := filepath.Join(tmp, "fmind.tmTheme")
	if err := os.WriteFile(themeTarget, []byte("fixture theme\n"), 0o600); err != nil {
		tb.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(source, "dot_config/bat/themes"), 0o755); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "dot_config/bat/themes/symlink_fmind.tmTheme.tmpl"), []byte(themeTarget+"\n"), 0o600); err != nil {
		tb.Fatal(err)
	}
	testkit.CopyFile(tb, filepath.Join(root, "run_after_dot-sync.sh"), filepath.Join(source, "run_after_dot-sync.sh"))
	if err := os.Chmod(filepath.Join(source, "run_after_dot-sync.sh"), 0o755); err != nil {
		tb.Fatal(err)
	}
	for _, tmpl := range []string{"run_onchange_after_bat-theme.sh.tmpl", "run_onchange_after_supagents.sh.tmpl"} {
		testkit.CopyFile(tb, filepath.Join(root, tmpl), filepath.Join(source, tmpl))
	}
	if oldDot {
		testkit.WriteExecutable(tb, filepath.Join(home, ".local/bin/dot"), "#!/bin/sh\necho \"old dot has no trust command\" >&2\nexit 99\n", 0o755)
	}
	chezmoiCfg := filepath.Join(tmp, "chezmoi.toml")
	if err := os.WriteFile(chezmoiCfg, nil, 0o600); err != nil {
		tb.Fatal(err)
	}
	log := filepath.Join(tmp, "events")
	env := []string{
		"HOME=" + home,
		"PATH=" + binDir + string(os.PathListSeparator) + "/usr/bin" + string(os.PathListSeparator) + "/bin",
		"MISE_TRUSTED_CONFIG_PATHS=" + home,
		"MISE_IGNORED_CONFIG_PATHS=" + filepath.Join(home, ".config", "mise"),
		"MISE_DATA_DIR=" + filepath.Join(tmp, "mise-data"),
		"REAL_MISE=" + realMise,
		"REAL_CHEZMOI=" + realChezmoi,
		"TASK_SOURCE=" + source,
		"TASK_CONFIG=" + chezmoiCfg,
		"TASK_LOG=" + log,
		"DOT_BINARY=" + dot,
		"FAIL_STEP=" + failStep,
	}
	res := testkit.Run(tb, testkit.RunOpts{Env: env, Timeout: taskBootstrapTimeout}, realMise, "-C", source, "run", task)
	if repeat {
		if res.ExitCode != 0 {
			tb.Fatalf("first run failed (%d): %s%s", res.ExitCode, res.Stdout, res.Stderr)
		}
		res = testkit.Run(tb, testkit.RunOpts{Env: env, Timeout: taskBootstrapTimeout}, realMise, "-C", source, "run", task)
	}
	var events []string
	if data, err := os.ReadFile(log); err == nil {
		for line := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
			if line != "" {
				events = append(events, line)
			}
		}
	}
	return res, home, events
}

func TestBootstrapFinishesTrustAndThemeInOneRun(t *testing.T) {
	t.Parallel()
	for _, task := range []string{"full", "install"} {
		for _, tc := range []struct {
			name   string
			oldDot bool
		}{
			{name: "fresh", oldDot: false},
			{name: "older-dot", oldDot: true},
		} {
			t.Run(task+"-"+tc.name, func(t *testing.T) {
				t.Parallel()
				repeat := task == "full" && !tc.oldDot
				res, home, events := runTaskBootstrap(t, task, tc.oldDot, "", repeat)
				if res.ExitCode != 0 {
					t.Fatalf("bootstrap failed (%d): %s%s", res.ExitCode, res.Stdout, res.Stderr)
				}
				src := filepath.Join(home, "source")
				want := []string{
					"repository-install",
					"seed",
					"global-install",
					"reshim",
					"deploy",
					"apply",
					"theme-cache",
					"dot sync --source " + src + " --quiet",
					"dot trust all " + src,
					"supagents-build",
					"supagents-clean",
					"completions",
				}
				if task == "install" {
					want = append(want, "hooks", "vim")
				}
				if repeat {
					want = append(want,
						"repository-install",
						"seed",
						"global-install",
						"reshim",
						"deploy",
						"apply",
						"dot sync --source "+src+" --quiet",
						"dot trust all "+src,
						"completions",
					)
				}
				if diff := cmp.Diff(want, events); diff != "" {
					t.Fatalf("events mismatch (-want +got):\n%s", diff)
				}
				agyBytes, err := os.ReadFile(filepath.Join(home, ".gemini/antigravity-cli/settings.json"))
				if err != nil {
					t.Fatal(err)
				}
				var agy map[string]any
				if err := json.Unmarshal(agyBytes, &agy); err != nil {
					t.Fatal(err)
				}
				tw, _ := agy["trustedWorkspaces"].([]any)
				if len(tw) != 1 || tw[0] != src {
					t.Fatalf("trustedWorkspaces = %v, want [%s]", tw, src)
				}
				if repeat && agy["editorMode"] != "vim" {
					t.Fatalf("unexpected agy settings after rerun: %v", agy)
				}
			})
		}
	}
}

func TestBootstrapFailureDoesNotRunHooksOrCompletions(t *testing.T) {
	t.Parallel()
	for _, failStep := range []string{"global-install", "deploy"} {
		t.Run(failStep, func(t *testing.T) {
			t.Parallel()
			res, _, events := runTaskBootstrap(t, "full", true, failStep, false)
			if res.ExitCode == 0 {
				t.Fatalf("expected failure on %s", failStep)
			}
			if len(events) == 0 || events[len(events)-1] != failStep {
				t.Fatalf("last event = %v, want %s", events, failStep)
			}
			if slices.Contains(events, "apply") {
				t.Fatalf("apply should not have run: %v", events)
			}
			for _, ev := range events {
				if strings.HasPrefix(ev, "dot ") || ev == "theme-cache" || ev == "supagents-build" {
					t.Fatalf("hook should not have run: %v", events)
				}
			}
		})
	}
}

func TestSupagentsOnchangeHookCompilesPrunesStaleAndSkipsUnchanged(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := testkit.RealTempDir(t)
	home := filepath.Join(tmp, "home with $dollar")
	source := filepath.Join(home, "source")
	if err := os.MkdirAll(filepath.Join(source, "dot_agents/supagents"), 0o755); err != nil {
		t.Fatal(err)
	}
	reviewerPath := filepath.Join(source, "dot_agents/supagents/fmind-review-code.md")
	if err := os.WriteFile(reviewerPath, []byte("---\nname: fmind-review-code\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	testkit.CopyFile(t, filepath.Join(root, "run_onchange_after_supagents.sh.tmpl"), filepath.Join(source, "run_onchange_after_supagents.sh.tmpl"))
	if err := os.WriteFile(filepath.Join(source, ".chezmoiignore"), []byte("dot_agents\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	chezmoiCfg := filepath.Join(tmp, "chezmoi.toml")
	if err := os.WriteFile(chezmoiCfg, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(tmp, "events")
	tool := testkit.WriteStub(t, filepath.Join(tmp, "fixture-tool"), "task-tool")
	shim := filepath.Join(home, ".local/share/mise/shims/supagents")
	if err := os.MkdirAll(filepath.Dir(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(tool, shim); err != nil {
		t.Fatal(err)
	}
	installedDir := filepath.Join(home, ".agents/supagents")
	if err := os.MkdirAll(installedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(installedDir, "fmind-review-retired.md")
	userFile := filepath.Join(installedDir, "custom-user-role.md")
	if err := os.WriteFile(stale, []byte("---\nname: fmind-review-retired\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(userFile, []byte("---\nname: custom-user-role\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	applyRun := func() []string {
		t.Helper()
		if err := os.WriteFile(log, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		testkit.RunChezmoi(t, source, chezmoiCfg, "", []string{
			"HOME=" + home,
			"PATH=/usr/bin:/bin",
			"TASK_LOG=" + log,
		}, "apply", "--force", "--destination", home, "--persistent-state", filepath.Join(tmp, "state.boltdb"))
		data, _ := os.ReadFile(log)
		var out []string
		for line := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
			if line != "" {
				out = append(out, line)
			}
		}
		return out
	}

	wantBuild := []string{"supagents-build", "supagents-clean"}
	if diff := cmp.Diff(wantBuild, applyRun()); diff != "" {
		t.Fatalf("initial apply mismatch (-want +got):\n%s", diff)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Fatal("stale reviewer file should have been pruned")
	}
	if _, err := os.Stat(userFile); err != nil {
		t.Fatalf("custom user file should be preserved: %v", err)
	}
	if got := applyRun(); len(got) != 0 {
		t.Fatalf("unchanged rerun got %v, want empty", got)
	}
	if err := os.WriteFile(reviewerPath, []byte("---\nname: fmind-review-code\n---\nupdated\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(wantBuild, applyRun()); diff != "" {
		t.Fatalf("modified source apply mismatch (-want +got):\n%s", diff)
	}
}

func TestRunOnchangeHooksRecoverAfterBareApplyBeforeToolInstall(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := testkit.RealTempDir(t)
	home := filepath.Join(tmp, "home")
	source := filepath.Join(home, "source")
	miseData := filepath.Join(tmp, "mise-data")
	if err := os.MkdirAll(filepath.Join(source, "dot_agents/supagents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "dot_agents/supagents/fmind-review-code.md"), []byte("---\nname: fmind-review-code\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	themeTarget := filepath.Join(tmp, "fmind.tmTheme")
	if err := os.WriteFile(themeTarget, []byte("fixture theme\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(source, "dot_config/bat/themes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "dot_config/bat/themes/symlink_fmind.tmTheme.tmpl"), []byte(themeTarget+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tmpl := range []string{"run_onchange_after_bat-theme.sh.tmpl", "run_onchange_after_supagents.sh.tmpl"} {
		testkit.CopyFile(t, filepath.Join(root, tmpl), filepath.Join(source, tmpl))
	}
	if err := os.WriteFile(filepath.Join(source, ".chezmoiignore"), []byte("dot_agents\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	chezmoiCfg := filepath.Join(tmp, "chezmoi.toml")
	if err := os.WriteFile(chezmoiCfg, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(tmp, "events")
	state := filepath.Join(tmp, "state.boltdb")

	applyRun := func() []string {
		t.Helper()
		if err := os.WriteFile(log, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		testkit.RunChezmoi(t, source, chezmoiCfg, "", []string{
			"HOME=" + home,
			"PATH=/usr/bin:/bin",
			"MISE_DATA_DIR=" + miseData,
			"TASK_LOG=" + log,
		}, "apply", "--force", "--destination", home, "--persistent-state", state)
		data, _ := os.ReadFile(log)
		var out []string
		for line := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
			if line != "" {
				out = append(out, line)
			}
		}
		return out
	}

	// Bare apply before bat/supagents are installed must succeed cleanly.
	if got := applyRun(); len(got) != 0 {
		t.Fatalf("bare apply before tool install got %v, want empty", got)
	}

	// Installing shims later without changing sources must trigger both onchange hooks.
	tool := testkit.WriteStub(t, filepath.Join(tmp, "fixture-tool"), "task-tool")
	for _, shimName := range []string{"bat", "supagents"} {
		shim := filepath.Join(miseData, "shims", shimName)
		if err := os.MkdirAll(filepath.Dir(shim), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(tool, shim); err != nil {
			t.Fatal(err)
		}
	}
	wantAfterInstall := []string{"theme-cache", "supagents-build", "supagents-clean"}
	if diff := cmp.Diff(wantAfterInstall, applyRun()); diff != "" {
		t.Fatalf("apply after tool install mismatch (-want +got):\n%s", diff)
	}

	// A subsequent unchanged apply must skip both hooks.
	if got := applyRun(); len(got) != 0 {
		t.Fatalf("subsequent unchanged apply got %v, want empty", got)
	}

	if runtime.GOOS != "linux" {
		return
	}
	// On Linux, systemd-user hook must also recover once XDG_RUNTIME_DIR/bus becomes available.
	sysSource := filepath.Join(tmp, "systemd-source")
	if err := os.MkdirAll(filepath.Join(sysSource, "dot_config/systemd/user"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sysSource, "dot_config/systemd/user/antigravity-cli-daemon-update.timer"), []byte("[Timer]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	testkit.CopyFile(t, filepath.Join(root, "run_onchange_after_systemd-user.sh.tmpl"), filepath.Join(sysSource, "run_onchange_after_systemd-user.sh.tmpl"))
	sysState := filepath.Join(tmp, "systemd-state.boltdb")
	sysLog := filepath.Join(tmp, "systemctl.log")
	sysBin := filepath.Join(tmp, "sysbin")
	fakeSystemctl := "#!/bin/sh\nif [ \"$2\" = \"show-environment\" ]; then\n  [ -n \"${XDG_RUNTIME_DIR:-}\" ] && [ -e \"${XDG_RUNTIME_DIR}/bus\" ]\n  exit $?\nfi\nif [ \"$2\" = \"is-active\" ]; then\n  exit 1\nfi\nprintf '%s\\n' \"$*\" >>\"${SYS_LOG}\"\n"
	testkit.WriteExecutable(t, filepath.Join(sysBin, "systemctl"), fakeSystemctl, 0o755)
	runSystemdApply := func(extraEnv ...string) []string {
		t.Helper()
		if err := os.WriteFile(sysLog, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		env := append([]string{
			"HOME=" + home,
			"PATH=" + sysBin + ":/usr/bin:/bin",
			"SYS_LOG=" + sysLog,
		}, extraEnv...)
		testkit.RunChezmoi(t, sysSource, chezmoiCfg, "", env, "apply", "--force", "--destination", home, "--persistent-state", sysState)
		data, _ := os.ReadFile(sysLog)
		var out []string
		for line := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
			if line != "" {
				out = append(out, line)
			}
		}
		return out
	}

	if got := runSystemdApply(); len(got) != 0 {
		t.Fatalf("systemd apply without XDG_RUNTIME_DIR got %v, want empty", got)
	}
	runtimeDir := filepath.Join(tmp, "runtime")
	if err := os.MkdirAll(runtimeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runtimeDir, "bus"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	wantSys := []string{
		"--user daemon-reload",
		"--user start antigravity-cli-daemon-update.timer",
	}
	if diff := cmp.Diff(wantSys, runSystemdApply("XDG_RUNTIME_DIR="+runtimeDir)); diff != "" {
		t.Fatalf("systemd apply after bus ready mismatch (-want +got):\n%s", diff)
	}
	if got := runSystemdApply("XDG_RUNTIME_DIR=" + runtimeDir); len(got) != 0 {
		t.Fatalf("unchanged systemd apply got %v, want empty", got)
	}
}

func TestRepositoryInstallCanRepairBrokenGlobalToolConfig(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	mise := testkit.RequireNativeBinary(t, "mise")
	tmp := testkit.RealTempDir(t)
	source := filepath.Join(tmp, "repository")
	globalCfg := filepath.Join(tmp, "global")
	runtimeDir := filepath.Join(tmp, "runtime")
	for _, d := range []string{source, globalCfg, runtimeDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(globalCfg, "config.toml"), []byte(fmt.Sprintf("[tools]\n\"pypi:fixture\" = \"path:%s\"\n", runtimeDir)), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := testkit.ReadTOMLMap(t, filepath.Join(root, "mise.toml"))
	srcTasks, _ := cfg["tasks"].(map[string]any)
	fullTask, _ := srcTasks["full"].(map[string]any)
	fullRun, _ := fullTask["run"].([]any)
	if len(fullRun) == 0 {
		t.Fatal("mise.toml tasks.full has no run commands")
	}
	repoInstallCmd, ok := fullRun[0].(string)
	if !ok || repoInstallCmd == "" {
		t.Fatalf("mise.toml tasks.full first command = %#v, want repo_mise install command", fullRun[0])
	}
	probeTOML, err := toml.Marshal(map[string]any{
		"settings": map[string]any{"task": map[string]any{"run_auto_install": false}},
		"vars":     cfg["vars"],
		"tasks": map[string]any{
			"probe": map[string]any{
				"env": map[string]any{"MISE_IGNORED_CONFIG_PATHS": false},
				"run": repoInstallCmd,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "mise.toml"), probeTOML, 0o600); err != nil {
		t.Fatal(err)
	}
	res := testkit.Run(t, testkit.RunOpts{
		Env: []string{
			"HOME=" + tmp,
			"PATH=" + filepath.Dir(mise) + string(os.PathListSeparator) + "/usr/bin:/bin",
			"MISE_CONFIG_DIR=" + globalCfg,
			"MISE_TRUSTED_CONFIG_PATHS=" + source,
			"MISE_OFFLINE=1",
		},
		Timeout: taskBootstrapTimeout,
	}, mise, "-C", source, "run", "probe")
	if res.ExitCode != 0 {
		t.Fatalf("probe failed (%d): %s%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	if _, err := os.Stat(filepath.Join(tmp, ".local/share/mise/installs")); err == nil {
		t.Fatal("unexpected installs created in offline probe")
	}
}
