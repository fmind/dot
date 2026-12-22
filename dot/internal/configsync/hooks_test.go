package configsync_test

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/configsync"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
)

func TestSystemdReloadHookRecoversAfterBareApplyAndUnitUpdate(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	home := filepath.Join(root, "home with spaces")
	units := filepath.Join(home, ".config", "systemd", "user")
	if err := os.MkdirAll(filepath.Join(units, "antigravity-cli-daemon.service.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"antigravity-cli-daemon.service.d/path.conf",
		"antigravity-cli-daemon-update.timer",
		"antigravity-cli-daemon-update.service",
	} {
		if err := os.WriteFile(filepath.Join(units, rel), []byte("[Unit]\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fakeBin := filepath.Join(root, "bin")
	if err := os.MkdirAll(fakeBin, 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(root, "systemctl.log")
	systemctl := filepath.Join(fakeBin, "systemctl")
	script := "#!/bin/sh\n" +
		"printf \"%s\\n\" \"$*\" >> \"${SYSTEMCTL_LOG}\"\n" +
		"if [ \"$2\" = \"show-environment\" ] && [ \"${NO_MANAGER:-0}\" = \"1\" ]; then exit 1; fi\n" +
		"if [ \"$2\" = \"is-active\" ]; then [ \"${DAEMON_ACTIVE:-0}\" = \"1\" ] && exit 0; exit 3; fi\n" +
		"exit 0\n"
	if err := os.WriteFile(systemctl, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	runHook := func(extra map[string]string) ([]string, string, error) {
		_ = os.Remove(logPath)
		env := map[string]string{
			"HOME":          home,
			"PATH":          fakeBin + ":/usr/bin:/bin",
			"SYSTEMCTL_LOG": logPath,
		}
		maps.Copy(env, extra)
		var errBuf bytes.Buffer
		_, err := configsync.SyncWorkstationHooks(t.Context(), configsync.HooksOptions{
			Source: root,
			Home:   home,
			OSName: "linux",
			Write:  true,
			Env:    env,
			Stderr: &errBuf,
		})
		var calls []string
		if raw, rerr := os.ReadFile(logPath); rerr == nil && len(raw) > 0 {
			calls = strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
		}
		return calls, errBuf.String(), err
	}

	calls, notice, err := runHook(map[string]string{"NO_MANAGER": "1"})
	if err != nil || strings.Join(calls, "|") != "--user show-environment" || notice != "" {
		t.Fatalf("NO_MANAGER = (%v, %q, %v)", calls, notice, err)
	}

	wantReload := strings.Join([]string{
		"--user show-environment",
		"--user daemon-reload",
		"--user start antigravity-cli-daemon-update.timer",
		"--user is-active --quiet antigravity-cli-daemon.service",
	}, "|")
	calls, notice, err = runHook(nil)
	if err != nil || strings.Join(calls, "|") != wantReload || notice != "" {
		t.Fatalf("first run = (%v, %q, %v)", calls, notice, err)
	}

	calls, notice, err = runHook(nil)
	if err != nil || strings.Join(calls, "|") != "--user show-environment" || notice != "" {
		t.Fatalf("second run = (%v, %q, %v)", calls, notice, err)
	}

	timer := filepath.Join(units, "antigravity-cli-daemon-update.timer")
	if err := os.WriteFile(timer, []byte("[Unit]\nDescription=updated\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	calls, notice, err = runHook(map[string]string{"DAEMON_ACTIVE": "1"})
	if err != nil || strings.Join(calls, "|") != wantReload || !strings.Contains(notice, "systemctl --user restart antigravity-cli-daemon.service") {
		t.Fatalf("active daemon update = (%v, %q, %v)", calls, notice, err)
	}

	failReload := "#!/bin/sh\nif [ \"$2\" = \"daemon-reload\" ]; then echo \"bus error\" >&2; exit 1; fi\nexit 0\n"
	if err := os.WriteFile(systemctl, []byte(failReload), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(timer, []byte("[Unit]\nDescription=fail-reload\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runHook(map[string]string{"DAEMON_ACTIVE": "1"}); err == nil || !strings.Contains(err.Error(), "daemon-reload failed") {
		t.Fatalf("expected daemon-reload failure, got %v", err)
	}

	failStart := "#!/bin/sh\nif [ \"$2\" = \"start\" ]; then echo \"unit missing\" >&2; exit 1; fi\nif [ \"$2\" = \"is-active\" ]; then exit 0; fi\nexit 0\n"
	if err := os.WriteFile(systemctl, []byte(failStart), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, notice, err := runHook(nil); err == nil || !strings.Contains(err.Error(), "start antigravity-cli-daemon-update.timer failed") || notice != "" {
		t.Fatalf("expected start failure without notice, got (%q, %v)", notice, err)
	}
}

func TestStaleSupagentsRejectsSymlinkedDirectory(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(outside, "fmind-review-old.md")
	if err := os.WriteFile(victim, []byte("# victim\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(filepath.Join(home, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(home, ".agents", "supagents")); err != nil {
		t.Fatal(err)
	}
	if _, err := configsync.StaleSupagents(home, nil); err == nil || !strings.Contains(strings.ToLower(err.Error()), "symlink") {
		t.Fatalf("expected symlink refusal, got %v", err)
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatalf("victim file missing: %v", err)
	}
}

type hookStubRunner struct {
	runFn func(ctx context.Context, args []string, opts runner.RunOptions) (runner.CommandResult, error)
}

func (h hookStubRunner) Which(cmd string) (string, bool) { return "/usr/bin/" + cmd, true }
func (h hookStubRunner) Run(ctx context.Context, args []string, opts runner.RunOptions) (runner.CommandResult, error) {
	return h.runFn(ctx, args, opts)
}

func (hookStubRunner) Interactive(context.Context, []string, runner.InteractiveOptions) (int, error) {
	return 0, nil
}
func (hookStubRunner) RequiresTTY() bool { return false }

func TestSystemdHookPropagatesCancelAndTimeout(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	home := filepath.Join(root, "home")
	unit := filepath.Join(home, ".config", "systemd", "user", "antigravity-cli-daemon-update.timer")
	if err := os.MkdirAll(filepath.Dir(unit), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unit, []byte("[Unit]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fakeBin := filepath.Join(root, "bin")
	if err := os.MkdirAll(fakeBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fakeBin, "systemctl"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"HOME": home, "PATH": fakeBin}

	// Canceled context during show-environment must return context.Canceled.
	_, err := configsync.SyncWorkstationHooks(t.Context(), configsync.HooksOptions{
		Source: root, Home: home, OSName: "linux", Write: true, Env: env,
		Runner: hookStubRunner{runFn: func(_ context.Context, _ []string, _ runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{}, context.Canceled
		}},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("show-environment cancel = %v, want context.Canceled", err)
	}

	// Timeout during show-environment must propagate timeout error.
	_, err = configsync.SyncWorkstationHooks(t.Context(), configsync.HooksOptions{
		Source: root, Home: home, OSName: "linux", Write: true, Env: env,
		Runner: hookStubRunner{runFn: func(_ context.Context, _ []string, _ runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{}, &errs.TimeoutError{Command: "systemctl"}
		}},
	})
	if errs.CodeOf(err) != errs.CodeTimeout {
		t.Fatalf("show-environment timeout = %v, want timeout error", err)
	}

	// Canceled context during is-active must return context.Canceled without writing stamp.
	_, err = configsync.SyncWorkstationHooks(t.Context(), configsync.HooksOptions{
		Source: root, Home: home, OSName: "linux", Write: true, Env: env,
		Runner: hookStubRunner{runFn: func(_ context.Context, args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if len(args) >= 3 && args[2] == "is-active" {
				return runner.CommandResult{}, context.Canceled
			}
			return runner.CommandResult{}, nil
		}},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("is-active cancel = %v, want context.Canceled", err)
	}
	if _, serr := os.Stat(filepath.Join(home, ".cache", "fmind-dot", "systemd-user.stamp")); serr == nil {
		t.Fatal("stamp must not be written when is-active was canceled")
	}

	// Timeout during is-active must also propagate timeout error without writing stamp.
	_, err = configsync.SyncWorkstationHooks(t.Context(), configsync.HooksOptions{
		Source: root, Home: home, OSName: "linux", Write: true, Env: env,
		Runner: hookStubRunner{runFn: func(_ context.Context, args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if len(args) >= 3 && args[2] == "is-active" {
				return runner.CommandResult{}, &errs.TimeoutError{Command: "systemctl"}
			}
			return runner.CommandResult{}, nil
		}},
	})
	if errs.CodeOf(err) != errs.CodeTimeout {
		t.Fatalf("is-active timeout = %v, want timeout error", err)
	}
	if _, serr := os.Stat(filepath.Join(home, ".cache", "fmind-dot", "systemd-user.stamp")); serr == nil {
		t.Fatal("stamp must not be written when is-active timed out")
	}
}

func TestBatThemeAndSupagentsHooks(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	home := filepath.Join(root, "home")
	theme := filepath.Join(home, ".config", "bat", "themes", "fmind.tmTheme")
	if err := os.MkdirAll(filepath.Dir(theme), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(theme, []byte("<plist/>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fakeBin := filepath.Join(root, "bin")
	if err := os.MkdirAll(fakeBin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"bat", "supagents"} {
		if err := os.WriteFile(filepath.Join(fakeBin, tool), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env := map[string]string{"HOME": home, "PATH": fakeBin}

	// Relative/empty bat --cache-dir fails closed without writing to CWD.
	for _, badOut := range []string{"", "relative/cache", "/a\n/b"} {
		_, err := configsync.SyncWorkstationHooks(t.Context(), configsync.HooksOptions{
			Source: root, Home: home, OSName: "linux", Write: true, Env: env,
			Runner: hookStubRunner{runFn: func(_ context.Context, args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				if len(args) >= 2 && args[1] == "--cache-dir" {
					return runner.CommandResult{Stdout: badOut}, nil
				}
				return runner.CommandResult{Stdout: "bat 0.25.0\n"}, nil
			}},
		})
		if err == nil {
			t.Fatalf("expected error for invalid bat --cache-dir %q", badOut)
		}
	}

	// Valid bat cache rebuild + supagents build/clean/prune.
	batCache := filepath.Join(root, "bat-cache")
	srcSup := filepath.Join(root, "dot_agents", "supagents")
	instSup := filepath.Join(home, ".agents", "supagents")
	if err := os.MkdirAll(srcSup, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(instSup, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcSup, "fmind-review-code.md"), []byte("# code\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(instSup, "fmind-review-retired.md")
	if err := os.WriteFile(stale, []byte("# retired\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var calls []string
	res, err := configsync.SyncWorkstationHooks(t.Context(), configsync.HooksOptions{
		Source: root, Home: home, OSName: "linux", Write: true, Env: env,
		Runner: hookStubRunner{runFn: func(_ context.Context, args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			calls = append(calls, strings.Join(args[1:], " "))
			if filepath.Base(args[0]) == "bat" && len(args) >= 2 && args[1] == "--cache-dir" {
				return runner.CommandResult{Stdout: batCache + "\n"}, nil
			}
			if filepath.Base(args[0]) == "bat" && len(args) >= 2 && args[1] == "--version" {
				return runner.CommandResult{Stdout: "bat 0.25.0\n"}, nil
			}
			if filepath.Base(args[0]) == "supagents" && len(args) >= 2 && args[1] == "--version" {
				return runner.CommandResult{Stdout: "supagents 1.0.0\n"}, nil
			}
			return runner.CommandResult{}, nil
		}},
	})
	if err != nil {
		t.Fatalf("SyncWorkstationHooks failed: %v", err)
	}
	if len(res) != 2 || res[0].Status != "changed" || res[1].Status != "changed" {
		t.Fatalf("unexpected hook results: %+v", res)
	}
	if _, serr := os.Stat(stale); !errors.Is(serr, os.ErrNotExist) {
		t.Fatalf("expected stale supagent pruned, err=%v", serr)
	}
	if !strings.Contains(strings.Join(calls, "|"), "cache --build") || !strings.Contains(strings.Join(calls, "|"), "clean --global") {
		t.Fatalf("missing expected hook commands: %v", calls)
	}
}

func TestSyncWorkstationHooksIsolatesXDGBusEnv(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", "/host/cache")
	t.Setenv("XDG_CONFIG_HOME", "/host/config")
	t.Setenv("XDG_DATA_HOME", "/host/data")
	t.Setenv("XDG_STATE_HOME", "/host/state")
	t.Setenv("XDG_RUNTIME_DIR", "/host/run")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/host/bus")
	root := t.TempDir()
	fakeBin := filepath.Join(root, "bin")
	if err := os.MkdirAll(fakeBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fakeBin, "systemctl"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fakeBin)
	home := filepath.Join(root, "home")
	unit := filepath.Join(home, ".config", "systemd", "user", "antigravity-cli-daemon-update.timer")
	if err := os.MkdirAll(filepath.Dir(unit), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unit, []byte("[Unit]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var seenEnv map[string]string
	_, err := configsync.SyncWorkstationHooks(t.Context(), configsync.HooksOptions{
		Source: root, Home: home, OSName: "linux", Write: false,
		Runner: hookStubRunner{runFn: func(_ context.Context, args []string, opts runner.RunOptions) (runner.CommandResult, error) {
			if filepath.Base(args[0]) == "systemctl" {
				seenEnv = opts.Env
			}
			return runner.CommandResult{}, nil
		}},
	})
	if err != nil {
		t.Fatalf("SyncWorkstationHooks isolated failed: %v", err)
	}
	if seenEnv == nil {
		t.Fatal("systemctl hook did not run")
	}
	for _, k := range []string{"XDG_CACHE_HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS"} {
		if _, leaked := seenEnv[k]; leaked {
			t.Fatalf("isolated hook leaked %s=%q", k, seenEnv[k])
		}
	}
}

func TestWorkstationHooksReadOnlyAndIdempotent(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	home := filepath.Join(root, "home")
	batCache := filepath.Join(root, "bat-cache")
	theme := filepath.Join(home, ".config", "bat", "themes", "fmind.tmTheme")
	srcSup := filepath.Join(root, "dot_agents", "supagents")
	instSup := filepath.Join(home, ".agents", "supagents")
	unit := filepath.Join(home, ".config", "systemd", "user", "antigravity-cli-daemon-update.timer")
	fakeBin := filepath.Join(root, "bin")
	for _, dir := range []string{filepath.Dir(theme), srcSup, instSup, filepath.Dir(unit), fakeBin} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(theme, []byte("<plist/>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcSup, "fmind-review-code.md"), []byte("# code\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(instSup, "fmind-review-retired.md")
	if err := os.WriteFile(stale, []byte("# retired\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unit, []byte("[Unit]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"bat", "supagents", "systemctl"} {
		if err := os.WriteFile(filepath.Join(fakeBin, tool), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	env := map[string]string{"HOME": home, "PATH": fakeBin}
	var calls []string
	mutating := []string{"cache --build", "build --strict", "clean --global", "daemon-reload", "start "}
	assertNoMutatingCalls := func(label string) {
		t.Helper()
		joined := strings.Join(calls, "|")
		for _, bad := range mutating {
			if strings.Contains(joined, bad) {
				t.Fatalf("%s invoked mutating call %q in %v", label, bad, calls)
			}
		}
	}
	stub := hookStubRunner{runFn: func(_ context.Context, args []string, _ runner.RunOptions) (runner.CommandResult, error) {
		cmdLine := filepath.Base(args[0]) + " " + strings.Join(args[1:], " ")
		calls = append(calls, cmdLine)
		switch filepath.Base(args[0]) {
		case "bat":
			if len(args) >= 2 && args[1] == "--cache-dir" {
				return runner.CommandResult{Stdout: batCache + "\n"}, nil
			}
			if len(args) >= 2 && args[1] == "--version" {
				return runner.CommandResult{Stdout: "bat 0.25.0\n"}, nil
			}
		case "supagents":
			if len(args) >= 2 && args[1] == "--version" {
				return runner.CommandResult{Stdout: "supagents 1.0.0\n"}, nil
			}
			if len(args) >= 2 && args[1] == "build" {
				for _, rel := range []string{
					".gemini/config/agents/fmind-review-code.md",
					".copilot/agents/fmind-review-code.agent.md",
					".pi/agent/agents/fmind-review-code.md",
				} {
					out := filepath.Join(home, rel)
					if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
						return runner.CommandResult{}, err
					}
					if err := os.WriteFile(out, []byte("# compiled\n"), 0o644); err != nil {
						return runner.CommandResult{}, err
					}
				}
			}
		case "systemctl":
			if len(args) >= 3 && args[2] == "is-active" {
				return runner.CommandResult{ReturnCode: 3}, nil
			}
		}
		return runner.CommandResult{}, nil
	}}

	// Sub-check 1: read-only mode reports all 3 hooks changed without mutating disk or invoking mutating tools.
	res, err := configsync.SyncWorkstationHooks(t.Context(), configsync.HooksOptions{
		Source: root, Home: home, OSName: "linux", Write: false, Env: env, Runner: stub,
	})
	if err != nil {
		t.Fatalf("read-only SyncWorkstationHooks failed: %v", err)
	}
	if len(res) != 3 {
		t.Fatalf("read-only results len = %d, want 3: %+v", len(res), res)
	}
	for _, r := range res {
		if r.Status != "changed" || r.Diff == "" {
			t.Fatalf("read-only hook %s = %+v, want changed with non-empty Diff", r.Spec, r)
		}
	}
	assertNoMutatingCalls("read-only")
	if _, serr := os.Stat(stale); serr != nil {
		t.Fatalf("read-only mode removed stale supagent: %v", serr)
	}
	for _, stamp := range []string{
		filepath.Join(batCache, "fmind-theme.stamp"),
		filepath.Join(home, ".cache", "fmind-dot", "supagents.stamp"),
		filepath.Join(home, ".cache", "fmind-dot", "systemd-user.stamp"),
	} {
		if _, serr := os.Stat(stamp); !errors.Is(serr, os.ErrNotExist) {
			t.Fatalf("read-only mode wrote stamp %s (err=%v)", stamp, serr)
		}
	}

	// Sub-check 2: apply updates all 3 hooks and removes stale supagent.
	calls = nil
	res, err = configsync.SyncWorkstationHooks(t.Context(), configsync.HooksOptions{
		Source: root, Home: home, OSName: "linux", Write: true, Env: env, Runner: stub,
	})
	if err != nil {
		t.Fatalf("apply SyncWorkstationHooks failed: %v", err)
	}
	if len(res) != 3 {
		t.Fatalf("apply results len = %d, want 3: %+v", len(res), res)
	}
	for _, r := range res {
		if r.Status != "changed" {
			t.Fatalf("apply hook %s = %+v, want changed", r.Spec, r)
		}
	}
	if _, serr := os.Stat(stale); !errors.Is(serr, os.ErrNotExist) {
		t.Fatalf("apply did not remove stale supagent: %v", serr)
	}

	// Repeat run is idempotent: all 3 hooks report ok with zero mutating calls.
	calls = nil
	res, err = configsync.SyncWorkstationHooks(t.Context(), configsync.HooksOptions{
		Source: root, Home: home, OSName: "linux", Write: true, Env: env, Runner: stub,
	})
	if err != nil {
		t.Fatalf("repeat SyncWorkstationHooks failed: %v", err)
	}
	if len(res) != 3 {
		t.Fatalf("repeat results len = %d, want 3: %+v", len(res), res)
	}
	for _, r := range res {
		if r.Status != "ok" {
			t.Fatalf("repeat hook %s = %+v, want ok", r.Spec, r)
		}
	}
	assertNoMutatingCalls("repeat")
}
