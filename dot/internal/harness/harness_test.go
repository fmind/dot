package harness_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/harness"
	"github.com/fmind/dot/dot/internal/runctx"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func envSliceToMap(env []string) map[string]string {
	m := make(map[string]string, len(env))
	for _, entry := range env {
		if k, v, ok := strings.Cut(entry, "="); ok {
			m[k] = v
		}
	}
	return m
}

func writeExec(t *testing.T, path string) {
	t.Helper()
	testkit.WriteExecutable(t, path, "#!/bin/sh\nexit 0\n", 0o755)
}

func TestRunUsageAndMissingTool(t *testing.T) {
	t.Parallel()
	err := harness.Run(t.Context(), "", nil, &runctx.State{Env: []string{"HOME=" + t.TempDir()}})
	if _, ok := errors.AsType[*errs.UsageError](err); !ok {
		t.Fatalf("empty tool = %v, want UsageError", err)
	}

	home := t.TempDir()
	err = harness.Run(t.Context(), "no-such-tool", nil, &runctx.State{
		Home: home,
		Env:  []string{"HOME=" + home, "PATH=/nonexistent"},
	})
	ec, ok := errors.AsType[*errs.ExitError](err)
	if !ok || ec.ExitCode() != 127 || !strings.Contains(ec.Error(), "command not found") {
		t.Fatalf("missing tool = %v, want ExitError(127)", err)
	}

	// Explicit path containing slash is checked directly.
	direct := filepath.Join(home, "direct-bin")
	writeExec(t, direct)
	var gotArgv []string
	err = harness.Run(t.Context(), direct, []string{"--flag"}, &runctx.State{
		Home: home,
		Env:  []string{"HOME=" + home, "PATH=/nonexistent"},
		ExecFn: func(argv0 string, argv, _ []string) error {
			gotArgv = append([]string{argv0}, argv...)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("direct path failed: %v", err)
	}
	if diff := cmp.Diff([]string{direct, direct, "--flag"}, gotArgv); diff != "" {
		t.Fatalf("direct argv mismatch (-want +got):\n%s", diff)
	}
}

func TestRunDeactivateShimBypassGlobalEnvAndDefaults(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	shims := filepath.Join(home, ".local/share/mise/shims")
	installs := filepath.Join(home, ".local/share/mise/installs/node/26/bin")
	other := filepath.Join(tmp, "other")
	realCopilot := filepath.Join(home, ".local/share/mise/installs/copilot/1.0/copilot")
	fakeMise := filepath.Join(tmp, "bin/mise")
	writeExec(t, realCopilot)
	writeExec(t, fakeMise)
	if err := os.MkdirAll(shims, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(installs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(fakeMise, filepath.Join(shims, "copilot")); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(home, ".config/mise/config.toml")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte("[env]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	agentBat := filepath.Join(home, ".config/bat/agent.conf")
	if err := os.MkdirAll(filepath.Dir(agentBat), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agentBat, []byte("--paging=never\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	r := &testkit.FakeRunner{
		RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
			switch {
			case len(args) >= 2 && args[1] == "deactivate":
				if opts.Env["MISE_SHELL"] != "bash" {
					t.Errorf("deactivate MISE_SHELL = %q, want bash", opts.Env["MISE_SHELL"])
				}
				return runner.CommandResult{
					Stdout: "unset REPO_VAR\n" +
						"unset -f ignored_func\n" +
						"export RESTORED='old'\\''line1\nline2'\n" +
						"export ANSI=$'a\\nb\\tc\\x21\\\"'\n" +
						"export DOUBLE=\"val\\$1\"\n" +
						"export BARE=plain\\ word\n" +
						"export PATH='" + other + ":/usr/bin'\n" +
						"if typeset -f __mise_clear_completions >/dev/null; then true; fi\n" +
						"unset __MISE_DIFF\n",
				}, nil
			case len(args) >= 4 && args[3] == "which":
				return runner.CommandResult{Stdout: realCopilot + "\n"}, nil
			case len(args) >= 4 && args[3] == "env":
				return runner.CommandResult{
					Stdout: `{"GLOBAL_OPT":"1","CALLER_WIN":"from-global","MISE_SKIP":"no","GOOGLE_WORKSPACE_CLI_SKIP":"no","PATH":"/bad","1BAD":"no"}`,
					Stderr: "mise WARN benign\n",
				}, nil
			default:
				t.Errorf("unexpected runner call: %v", args)
				return runner.CommandResult{ReturnCode: 1}, nil
			}
		},
	}

	var stderr bytes.Buffer
	var execBin string
	var execArgv, execEnv []string
	err := harness.Run(t.Context(), "copilot", []string{"-p", "hi"}, &runctx.State{
		Home: home + "/",
		Env: []string{
			"HOME=" + home,
			"PATH=" + installs + "/:" + shims + "/:" + other + ":/usr/bin",
			"__MISE_DIFF=opaque",
			"MISE_SHELL=fish",
			"__MISE_SHIM=1",
			"__MISE_ENV_CACHE_KEY=k",
			"REPO_VAR=leaked",
			"RESTORED=overridden",
			"CALLER_WIN=from-caller",
			"ZELLIJ=0",
		},
		Stderr: &stderr,
		Runner: r,
		ExecFn: func(argv0 string, argv, envv []string) error {
			execBin = argv0
			execArgv = argv
			execEnv = envv
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if execBin != realCopilot {
		t.Fatalf("execBin = %q, want %q", execBin, realCopilot)
	}
	if diff := cmp.Diff([]string{realCopilot, "-p", "hi"}, execArgv); diff != "" {
		t.Fatalf("argv mismatch (-want +got):\n%s", diff)
	}
	if !strings.Contains(stderr.String(), "mise WARN benign") {
		t.Fatalf("stderr did not forward mise warning: %q", stderr.String())
	}
	got := envSliceToMap(execEnv)
	pathEntries := strings.Split(got["PATH"], ":")
	if pathEntries[0] != shims || slices.Contains(pathEntries, installs) {
		t.Fatalf("bad PATH: %v", pathEntries)
	}
	for _, wantUnset := range []string{"REPO_VAR", "__MISE_DIFF", "MISE_SHELL", "__MISE_SHIM", "__MISE_ENV_CACHE_KEY", "MISE_SKIP", "GOOGLE_WORKSPACE_CLI_SKIP", "1BAD"} {
		if _, ok := got[wantUnset]; ok {
			t.Errorf("expected %s unset, got %q", wantUnset, got[wantUnset])
		}
	}
	for k, want := range map[string]string{
		"RESTORED":                              "old'line1\nline2",
		"ANSI":                                  "a\nb\tc!\"",
		"DOUBLE":                                "val$1",
		"BARE":                                  "plain word",
		"GLOBAL_OPT":                            "1",
		"CALLER_WIN":                            "from-caller",
		"DO_NOT_TRACK":                          "1",
		"GIT_EDITOR":                            "false",
		"GIT_TERMINAL_PROMPT":                   "0",
		"GH_PROMPT_DISABLED":                    "1",
		"CLOUDSDK_CORE_DISABLE_PROMPTS":         "1",
		"PAGER":                                 "cat",
		"AWS_PAGER":                             "",
		"BAT_PAGING":                            "never",
		"BAT_CONFIG_PATH":                       agentBat,
		"COPILOT_DISABLE_LOGIN_SHELL_ENV":       "1",
		"COPILOT_TELEMETRY_DISABLED":            "true",
		"COPILOT_DISABLE_DESKTOP_NOTIFICATIONS": "1",
	} {
		if got[k] != want {
			t.Errorf("env[%s] = %q, want %q", k, got[k], want)
		}
	}
}

func TestRunErrorPathsAndPiDefaults(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	binDir := filepath.Join(home, "bin")
	writeExec(t, filepath.Join(binDir, "pi"))
	writeExec(t, filepath.Join(binDir, "mise"))

	// Missing mise when __MISE_DIFF is set exits 127.
	err := harness.Run(t.Context(), "pi", nil, &runctx.State{
		Home: home,
		Env:  []string{"HOME=" + home, "PATH=" + filepath.Join(home, "empty"), "__MISE_DIFF=x"},
	})
	if ec, ok := errors.AsType[*errs.ExitError](err); !ok || ec.ExitCode() != 127 {
		t.Fatalf("missing mise on deactivate = %v, want ExitError(127)", err)
	}

	// Failed deactivate returns error.
	failDeact := &testkit.FakeRunner{
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{ReturnCode: 1}, nil
		},
	}
	err = harness.Run(t.Context(), "pi", nil, &runctx.State{
		Home:   home,
		Env:    []string{"HOME=" + home, "PATH=" + binDir, "__MISE_DIFF=x"},
		Runner: failDeact,
	})
	if err == nil || !strings.Contains(err.Error(), "deactivate") {
		t.Fatalf("failed deactivate = %v", err)
	}

	// Bad global mise env JSON warns without failing launch, and pi sets PI_SKIP_VERSION_CHECK.
	cfgPath := filepath.Join(home, ".config/mise/config.toml")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte("[env]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		res     runner.CommandResult
		wantMsg string
	}{
		{"load_fail", runner.CommandResult{ReturnCode: 1}, "failed to load global mise env"},
		{"parse_fail", runner.CommandResult{Stdout: "not-json"}, "failed to parse global mise env"},
	} {
		var stderr bytes.Buffer
		var execEnv []string
		r := &testkit.FakeRunner{
			RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return tc.res, nil
			},
		}
		err = harness.Run(t.Context(), "pi", nil, &runctx.State{
			Home:   home,
			Env:    []string{"HOME=" + home, "PATH=" + binDir, "DO_NOT_TRACK=0"},
			Stderr: &stderr,
			Runner: r,
			ExecFn: func(_ string, _, envv []string) error {
				execEnv = envv
				return nil
			},
		})
		if err != nil {
			t.Fatalf("%s failed: %v", tc.name, err)
		}
		if !strings.Contains(stderr.String(), tc.wantMsg) {
			t.Fatalf("%s stderr = %q, want %q", tc.name, stderr.String(), tc.wantMsg)
		}
		got := envSliceToMap(execEnv)
		if got["PI_SKIP_VERSION_CHECK"] != "1" || got["DO_NOT_TRACK"] != "0" {
			t.Fatalf("%s env mismatch: PI=%q DNT=%q", tc.name, got["PI_SKIP_VERSION_CHECK"], got["DO_NOT_TRACK"])
		}
	}

	// Shim bypass cases: relative ../mise symlink resolves directly, failed mise which, non-executable target, and ExecFn error.
	shims := filepath.Join(home, ".local/share/mise/shims")
	relMise := filepath.Join(home, ".local/share/mise/mise")
	writeExec(t, relMise)
	if err := os.MkdirAll(shims, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../mise", filepath.Join(shims, "tool-a")); err != nil {
		t.Fatal(err)
	}
	realTool := filepath.Join(binDir, "real-tool-a")
	writeExec(t, realTool)
	var relExecBin string
	relOK := &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if len(args) > 0 && args[0] == relMise {
				return runner.CommandResult{Stdout: realTool + "\n"}, nil
			}
			return runner.CommandResult{ReturnCode: 1}, nil
		},
	}
	if err := harness.Run(t.Context(), "tool-a", nil, &runctx.State{
		Home:   home,
		Env:    []string{"HOME=" + home, "PATH=" + shims},
		Runner: relOK,
		ExecFn: func(bin string, _, _ []string) error { relExecBin = bin; return nil },
	}); err != nil || relExecBin != realTool {
		t.Fatalf("relative shim bypass = (%q, %v), want (%q, nil)", relExecBin, err, realTool)
	}

	whichFail := &testkit.FakeRunner{
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{ReturnCode: 1}, nil
		},
	}
	err = harness.Run(t.Context(), "tool-a", nil, &runctx.State{
		Home:   home,
		Env:    []string{"HOME=" + home, "PATH=" + shims + ":" + binDir},
		Runner: whichFail,
	})
	if ec, ok := errors.AsType[*errs.ExitError](err); !ok || ec.ExitCode() != 127 || !strings.Contains(ec.Error(), "resolve mise shim") {
		t.Fatalf("which fail = %v", err)
	}

	nonExec := &testkit.FakeRunner{
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: "/nonexistent/bin\n"}, nil
		},
	}
	err = harness.Run(t.Context(), "tool-a", nil, &runctx.State{
		Home:   home,
		Env:    []string{"HOME=" + home, "PATH=" + shims + ":" + binDir},
		Runner: nonExec,
	})
	if ec, ok := errors.AsType[*errs.ExitError](err); !ok || ec.ExitCode() != 127 || !strings.Contains(ec.Error(), "not executable") {
		t.Fatalf("non-exec target = %v", err)
	}

	execBoom := errors.New("boom")
	err = harness.Run(t.Context(), "pi", nil, &runctx.State{
		Home: home,
		Env:  []string{"HOME=" + home, "PATH=" + binDir},
		Runner: &testkit.FakeRunner{
			RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return runner.CommandResult{Stdout: "{}"}, nil
			},
		},
		ExecFn: func(string, []string, []string) error { return execBoom },
	})
	if !errors.Is(err, execBoom) {
		t.Fatalf("exec error = %v, want %v", err, execBoom)
	}
}

func TestUnsetFunctionPreservesEnvAndPathQualifiedShim(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	shims := filepath.Join(home, ".local/share/mise/shims")
	binDir := filepath.Join(home, "bin")
	miseBin := filepath.Join(binDir, "mise")
	realCopilot := filepath.Join(binDir, "real-copilot")
	writeExec(t, miseBin)
	writeExec(t, realCopilot)
	if err := os.MkdirAll(shims, 0o755); err != nil {
		t.Fatal(err)
	}
	shimCopilot := filepath.Join(shims, "copilot")
	if err := os.Symlink(miseBin, shimCopilot); err != nil {
		t.Fatal(err)
	}

	var whichArg string
	var execBin string
	var execEnv []string
	r := &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if len(args) >= 2 && args[1] == "deactivate" {
				return runner.CommandResult{Stdout: "unset -f KEEP_ME; unset DROP_ME;\n"}, nil
			}
			if len(args) >= 6 && args[3] == "which" && args[4] == "--" {
				whichArg = args[5]
				return runner.CommandResult{Stdout: realCopilot + "\n"}, nil
			}
			return runner.CommandResult{Stdout: "{}"}, nil
		},
	}
	if err := harness.Run(t.Context(), shimCopilot, nil, &runctx.State{
		Home:   home,
		Env:    []string{"HOME=" + home, "PATH=" + binDir, "__MISE_DIFF=x", "KEEP_ME=1", "DROP_ME=1"},
		Runner: r,
		ExecFn: func(bin string, _, envv []string) error {
			execBin = bin
			execEnv = envv
			return nil
		},
	}); err != nil {
		t.Fatalf("path-qualified shim launch failed: %v", err)
	}
	if whichArg != "copilot" || execBin != realCopilot {
		t.Fatalf("mise which arg = %q, execBin = %q, want copilot and %q", whichArg, execBin, realCopilot)
	}
	got := envSliceToMap(execEnv)
	if got["KEEP_ME"] != "1" {
		t.Fatalf("unset -f deleted env var KEEP_ME: %+v", got)
	}
	if _, ok := got["DROP_ME"]; ok {
		t.Fatalf("unset failed to delete DROP_ME: %+v", got)
	}
	if got["COPILOT_TELEMETRY_DISABLED"] != "true" {
		t.Fatalf("path-qualified copilot missing defaults: %+v", got)
	}
}
