package workstation_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/testkit"
)

const taskBootstrapTimeout = 60 * time.Second

func taskToolScript(py string) string {
	return fmt.Sprintf(`#!%s
import os
from pathlib import Path
import sys

home = Path.home()
tool = Path(sys.argv[0]).name
args = sys.argv[1:]
def record(event):
    with Path(os.environ["TASK_LOG"]).open("a") as stream:
        stream.write(event + "\n")

if tool == "mise":
    if args[:1] == ["prune"]:
        record("prune")
        raise SystemExit(0)
    if args[:1] == ["reshim"]:
        if os.environ.get("MISE_IGNORED_CONFIG_PATHS"):
            sys.stderr.write("reshim inherited MISE_IGNORED_CONFIG_PATHS\n")
            raise SystemExit(45)
        record("reshim")
        raise SystemExit(0)
    if "install" in args and "--locked" in args:
        if "-C" in args:
            if os.environ.get("MISE_IGNORED_CONFIG_PATHS"):
                sys.stderr.write("global-install inherited MISE_IGNORED_CONFIG_PATHS\n")
                raise SystemExit(46)
            record("global-install")
            if os.environ.get("FAIL_STEP") == "global-install":
                raise SystemExit(42)
            mise_data = Path(os.environ.get("MISE_DATA_DIR") or (home / ".local/share/mise"))
            for shim in ("bat", "supagents"):
                target = mise_data / "shims" / shim
                target.parent.mkdir(parents=True, exist_ok=True)
                if not target.exists():
                    target.symlink_to(__file__)
        else:
            if not os.environ.get("MISE_IGNORED_CONFIG_PATHS"):
                sys.stderr.write("repository-install missing MISE_IGNORED_CONFIG_PATHS\n")
                raise SystemExit(47)
            record("repository-install")
        raise SystemExit(0)
    os.execv(os.environ["REAL_MISE"], [os.environ["REAL_MISE"], *args])
elif tool == "chezmoi":
    if "scripts" not in args and os.environ.get("MISE_IGNORED_CONFIG_PATHS"):
        sys.stderr.write("chezmoi apply inherited MISE_IGNORED_CONFIG_PATHS\n")
        raise SystemExit(48)
    record("seed" if "scripts" in args else "apply")
    os.execv(os.environ["REAL_CHEZMOI"], [os.environ["REAL_CHEZMOI"],
        "--source", os.environ["TASK_SOURCE"], "--destination", str(home),
        "--config", os.environ["TASK_CONFIG"],
        "--persistent-state", str(home / "chezmoi-state.boltdb"), *args])
elif tool == "bat":
    cache = home / ".cache/bat"
    if args == ["--cache-dir"]:
        print(cache)
    elif args == ["--version"]:
        print("bat fixture")
    elif args == ["cache", "--build"]:
        cache.mkdir(parents=True, exist_ok=True)
        record("theme-cache")
    else:
        raise SystemExit(43)
elif tool == "supagents":
    if args == ["--version"]:
        print(os.environ.get("SUPAGENTS_VERSION", "supagents version 4.0.0"))
    elif args[:1] == ["build"]:
        for rel in (
            ".gemini/config/agents/fmind-review-code.md",
            ".copilot/agents/fmind-review-code.agent.md",
            ".pi/agent/agents/fmind-review-code.md",
        ):
            out = home / rel
            out.parent.mkdir(parents=True, exist_ok=True)
            out.write_text("---\nname: fmind-review-code\n---\n")
        record("supagents-build")
    elif args[:1] == ["clean"]:
        if "--no-input" not in args:
            raise SystemExit(44)
        record("supagents-clean")
    else:
        raise SystemExit(43)
elif tool == "dot":
    record("dot " + " ".join(args))
    os.execv(os.environ["DOT_BINARY"], ["dot", *args])
elif tool == "lefthook":
    record("hooks")
elif tool == "nvim":
    if os.environ.get("MISE_IGNORED_CONFIG_PATHS"):
        sys.stderr.write("nvim inherited MISE_IGNORED_CONFIG_PATHS\n")
        raise SystemExit(49)
    record("vim")
elif args == ["deploy"]:
    record("deploy")
    if os.environ.get("FAIL_STEP") == "deploy":
        raise SystemExit(42)
    dot = home / ".local/bin/dot"
    dot.parent.mkdir(parents=True, exist_ok=True)
    dot.unlink(missing_ok=True)
    dot.symlink_to(__file__)
else:
    record(" ".join(args))
`, py)
}

func runTaskBootstrap(tb testing.TB, task string, oldDot bool, failStep string, repeat bool) (testkit.Result, string, []string) {
	tb.Helper()
	root := testkit.RepoRoot(tb)
	dot := testkit.DotBinary(tb)
	py := testkit.RequireNativeBinary(tb, "python3")
	realMise := testkit.RequireNativeBinary(tb, "mise")
	realChezmoi := testkit.RequireNativeBinary(tb, "chezmoi")

	tmp := testkit.RealTempDir(tb)
	home := filepath.Join(tmp, "home with spaces")
	source := filepath.Join(home, "source")
	binDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(source, 0o755); err != nil {
		tb.Fatal(err)
	}
	tool := testkit.WriteExecutable(tb, filepath.Join(binDir, "fixture-tool"), taskToolScript(py), 0o755)
	for _, name := range []string{"mise", "chezmoi", "go", "lefthook", "nvim"} {
		if err := os.Symlink(tool, filepath.Join(binDir, name)); err != nil {
			tb.Fatal(err)
		}
	}

	cfg := readTOMLMap(tb, filepath.Join(root, "mise.toml"))
	subset := map[string]any{
		"settings": map[string]any{
			"task": map[string]any{"run_auto_install": false},
		},
		"env": cfg["env"],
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
	repoInstallDst := filepath.Join(source, ".mise/tasks/_repo-install.sh")
	copyFile(tb, filepath.Join(root, ".mise/tasks/_repo-install.sh"), repoInstallDst)
	if err := os.Chmod(repoInstallDst, 0o755); err != nil {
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
	copyFile(tb, filepath.Join(root, "run_after_dot-sync.sh"), filepath.Join(source, "run_after_dot-sync.sh"))
	if err := os.Chmod(filepath.Join(source, "run_after_dot-sync.sh"), 0o755); err != nil {
		tb.Fatal(err)
	}
	for _, tmpl := range []string{"run_onchange_after_bat-theme.sh.tmpl", "run_onchange_after_supagents.sh.tmpl"} {
		copyFile(tb, filepath.Join(root, tmpl), filepath.Join(source, tmpl))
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
	py := testkit.RequireNativeBinary(t, "python3")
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
	copyFile(t, filepath.Join(root, "run_onchange_after_supagents.sh.tmpl"), filepath.Join(source, "run_onchange_after_supagents.sh.tmpl"))
	if err := os.WriteFile(filepath.Join(source, ".chezmoiignore"), []byte("dot_agents\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	chezmoiCfg := filepath.Join(tmp, "chezmoi.toml")
	if err := os.WriteFile(chezmoiCfg, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(tmp, "events")
	tool := testkit.WriteExecutable(t, filepath.Join(tmp, "fixture-tool"), taskToolScript(py), 0o755)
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
	probeTOML, err := toml.Marshal(map[string]any{
		"settings": map[string]any{"task": map[string]any{"run_auto_install": false}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "mise.toml"), probeTOML, 0o600); err != nil {
		t.Fatal(err)
	}
	repoInstallDst := filepath.Join(source, ".mise/tasks/_repo-install.sh")
	copyFile(t, filepath.Join(root, ".mise/tasks/_repo-install.sh"), repoInstallDst)
	if err := os.Chmod(repoInstallDst, 0o755); err != nil {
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
	}, mise, "-C", source, "run", "_repo-install")
	if res.ExitCode != 0 {
		t.Fatalf("probe failed (%d): %s%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	if _, err := os.Stat(filepath.Join(tmp, ".local/share/mise/installs")); err == nil {
		t.Fatal("unexpected installs created in offline probe")
	}
}
