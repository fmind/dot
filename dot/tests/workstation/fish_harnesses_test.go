package workstation_test

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestHarnessWrapperIsolatesMiseInstallsAndPreservesParentShell(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	dotHarness := filepath.Join(root, "dot_local/bin/executable_dot-harness")
	for _, wrapper := range []string{"agy", "copilot", "pi"} {
		t.Run(wrapper, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			binDir := filepath.Join(tmp, "bin")
			shims := filepath.Join(tmp, ".local/share/mise/shims")
			installs := filepath.Join(tmp, ".local/share/mise/installs/python/3.14/bin")
			other := filepath.Join(tmp, "other")
			for _, d := range []string{binDir, shims, installs, other} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(dotHarness, filepath.Join(binDir, "dot-harness")); err != nil {
				t.Fatal(err)
			}
			stub := "#!/bin/sh\n" +
				`printf "PATH=%s\n" "$PATH"` + "\n" +
				`printf "MISE_SHELL=%s\n" "${MISE_SHELL:-unset}"` + "\n" +
				`printf "__MISE_DIFF=%s\n" "${__MISE_DIFF:-unset}"` + "\n" +
				`printf "GIT_EDITOR=%s\n" "${GIT_EDITOR:-unset}"` + "\n" +
				`printf "GIT_TERMINAL_PROMPT=%s\n" "${GIT_TERMINAL_PROMPT:-unset}"` + "\n" +
				`printf "GH_PROMPT_DISABLED=%s\n" "${GH_PROMPT_DISABLED:-unset}"` + "\n" +
				`printf "CLOUDSDK_CORE_DISABLE_PROMPTS=%s\n" "${CLOUDSDK_CORE_DISABLE_PROMPTS:-unset}"` + "\n" +
				`printf "PAGER=%s\n" "${PAGER:-unset}"` + "\n" +
				`printf "GIT_PAGER=%s\n" "${GIT_PAGER:-unset}"` + "\n" +
				`printf "GH_PAGER=%s\n" "${GH_PAGER:-unset}"` + "\n" +
				`printf "MANPAGER=%s\n" "${MANPAGER:-unset}"` + "\n" +
				`printf "AWS_PAGER=%s\n" "${AWS_PAGER-unset}"` + "\n" +
				`printf "BAT_PAGING=%s\n" "${BAT_PAGING:-unset}"` + "\n" +
				`printf "BAT_CONFIG_PATH=%s\n" "${BAT_CONFIG_PATH:-unset}"` + "\n" +
				`printf "GOOGLE_WORKSPACE_CLI_CONFIG_DIR=%s\n" "${GOOGLE_WORKSPACE_CLI_CONFIG_DIR:-unset}"` + "\n" +
				`printf "BRAIN_GWS_READONLY=%s\n" "${BRAIN_GWS_READONLY:-unset}"` + "\n" +
				`printf "COPILOT_DISABLE_LOGIN_SHELL_ENV=%s\n" "${COPILOT_DISABLE_LOGIN_SHELL_ENV:-unset}"` + "\n" +
				`printf "COPILOT_TELEMETRY_DISABLED=%s\n" "${COPILOT_TELEMETRY_DISABLED:-unset}"` + "\n" +
				`printf "COPILOT_DISABLE_DESKTOP_NOTIFICATIONS=%s\n" "${COPILOT_DISABLE_DESKTOP_NOTIFICATIONS:-unset}"` + "\n" +
				`printf "PI_SKIP_VERSION_CHECK=%s\n" "${PI_SKIP_VERSION_CHECK:-unset}"` + "\n" +
				`printf "ARGS=%s\n" "$*"` + "\n"
			testkit.WriteExecutable(t, filepath.Join(other, wrapper), stub, 0o755)
			testkit.WriteExecutable(t, filepath.Join(other, "mise"), "#!/bin/sh\n[ \"$1\" = \"deactivate\" ] && exit 0\nexit 1\n", 0o755)

			script := fmt.Sprintf(
				`set -gx PATH %q %q %q %q /usr/bin /bin; `+
					`set -p fish_function_path %q; `+
					`set -gx MISE_SHELL fish; set -gx __MISE_DIFF eJyr; `+
					`set -gx GOOGLE_WORKSPACE_CLI_CONFIG_DIR %q; `+
					`set -gx BRAIN_GWS_READONLY require; `+
					`source dot_config/fish/config.fish; %s --version; `+
					`printf "AFTER_PATH=%%s\n" (string join : -- $PATH); `+
					`printf "AFTER_MISE_SHELL=%%s\n" "$MISE_SHELL"; `+
					`printf "AFTER_GWS_DIR=%%s\n" "$GOOGLE_WORKSPACE_CLI_CONFIG_DIR"; `+
					`printf "AFTER_GWS_RO=%%s\n" "$BRAIN_GWS_READONLY"; `+
					`printf "AFTER_COPILOT_NOTIFY=%%s\n" "$COPILOT_DISABLE_DESKTOP_NOTIFICATIONS"; `+
					`printf "AFTER_COPILOT_LOGIN=%%s\n" "$COPILOT_DISABLE_LOGIN_SHELL_ENV"; `+
					`printf "AFTER_PI_SKIP=%%s\n" "$PI_SKIP_VERSION_CHECK"`+"\n",
				installs, binDir, other, shims, filepath.Join(root, "dot_config/fish/functions"), filepath.Join(tmp, "gws-personal"), wrapper,
			)
			parseKV := func(out string) map[string]string {
				m := make(map[string]string)
				for _, line := range splitLines(out) {
					k, v, ok := strings.Cut(line, "=")
					if ok {
						m[k] = v
					}
				}
				return m
			}
			res := runFishNoCfg(t, script, fishOpts{
				env:     []string{"HOME=" + tmp, "PATH=/usr/bin:/bin"},
				timeout: 10 * time.Second,
			})
			if res.ExitCode != 0 || res.Stderr != "" {
				t.Fatalf("wrapper %s failed: %+v", wrapper, res)
			}
			lines := parseKV(res.Stdout)
			childPath := strings.Split(lines["PATH"], ":")
			if childPath[0] != shims || slices.Contains(childPath, installs) {
				t.Fatalf("bad child PATH: %v", childPath)
			}
			countShims := 0
			for _, p := range childPath {
				if p == shims {
					countShims++
				}
			}
			if countShims != 1 {
				t.Fatalf("expected shims once, got %d in %v", countShims, childPath)
			}
			for k, want := range map[string]string{
				"MISE_SHELL":                      "unset",
				"__MISE_DIFF":                     "unset",
				"GIT_EDITOR":                      "false",
				"GIT_TERMINAL_PROMPT":             "0",
				"GH_PROMPT_DISABLED":              "1",
				"CLOUDSDK_CORE_DISABLE_PROMPTS":   "1",
				"PAGER":                           "cat",
				"GIT_PAGER":                       "cat",
				"GH_PAGER":                        "cat",
				"MANPAGER":                        "cat",
				"AWS_PAGER":                       "",
				"BAT_PAGING":                      "never",
				"BAT_CONFIG_PATH":                 "unset",
				"GOOGLE_WORKSPACE_CLI_CONFIG_DIR": filepath.Join(tmp, "gws-personal"),
				"BRAIN_GWS_READONLY":              "require",
				"ARGS":                            "--version",
				"AFTER_MISE_SHELL":                "fish",
				"AFTER_GWS_DIR":                   filepath.Join(tmp, "gws-personal"),
				"AFTER_GWS_RO":                    "require",
				"AFTER_COPILOT_NOTIFY":            "",
				"AFTER_COPILOT_LOGIN":             "",
				"AFTER_PI_SKIP":                   "",
			} {
				if lines[k] != want {
					t.Fatalf("%s = %q, want %q", k, lines[k], want)
				}
			}
			if !slices.Contains(strings.Split(lines["AFTER_PATH"], ":"), installs) {
				t.Fatalf("parent PATH lost installs dir: %q", lines["AFTER_PATH"])
			}
			switch wrapper {
			case "copilot":
				if lines["COPILOT_DISABLE_LOGIN_SHELL_ENV"] != "1" || lines["COPILOT_TELEMETRY_DISABLED"] != "true" {
					t.Fatalf("missing copilot env defaults: %v", lines)
				}
				if lines["COPILOT_DISABLE_DESKTOP_NOTIFICATIONS"] != "unset" || lines["PI_SKIP_VERSION_CHECK"] != "unset" {
					t.Fatalf("unexpected copilot env flags: %v", lines)
				}
			case "pi":
				if lines["PI_SKIP_VERSION_CHECK"] != "1" || lines["COPILOT_DISABLE_LOGIN_SHELL_ENV"] != "unset" {
					t.Fatalf("unexpected pi env flags: %v", lines)
				}
			default:
				if lines["PI_SKIP_VERSION_CHECK"] != "unset" || lines["COPILOT_DISABLE_LOGIN_SHELL_ENV"] != "unset" {
					t.Fatalf("unexpected harness env flags for %s: %v", wrapper, lines)
				}
			}

			agentBat := filepath.Join(tmp, ".config/bat/agent.conf")
			if err := os.MkdirAll(filepath.Dir(agentBat), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(agentBat, []byte("--color=\"never\"\n--paging=\"never\"\n--style=\"plain\"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			batRes := runFishNoCfg(t, script+`printf "AFTER_BAT_CONFIG_PATH=%s\n" "$BAT_CONFIG_PATH"`+"\n", fishOpts{
				env:     []string{"HOME=" + tmp, "PATH=/usr/bin:/bin"},
				timeout: 10 * time.Second,
			})
			batLines := parseKV(batRes.Stdout)
			if batLines["BAT_CONFIG_PATH"] != agentBat || batLines["AFTER_BAT_CONFIG_PATH"] != "" {
				t.Fatalf("bat config isolation failed: %v", batLines)
			}

			if wrapper == "copilot" {
				zellijRes := runFishNoCfg(t, script, fishOpts{
					env:     []string{"HOME=" + tmp, "PATH=/usr/bin:/bin", "ZELLIJ=0"},
					timeout: 10 * time.Second,
				})
				zLines := parseKV(zellijRes.Stdout)
				if zLines["COPILOT_DISABLE_DESKTOP_NOTIFICATIONS"] != "1" || zLines["AFTER_COPILOT_NOTIFY"] != "" {
					t.Fatalf("copilot zellij notification toggle failed: %v", zLines)
				}
				noInject := runFishNoCfg(t, strings.Replace(script, "copilot --version;", "copilot -p hi;", 1), fishOpts{
					env:     []string{"HOME=" + tmp, "PATH=/usr/bin:/bin"},
					timeout: 10 * time.Second,
				})
				if gotArgs := parseKV(noInject.Stdout)["ARGS"]; gotArgs != "-p hi" {
					t.Fatalf("copilot wrapper injected unexpected flags: ARGS=%q, want %q", gotArgs, "-p hi")
				}
			}
		})
	}
}

func TestDotHarnessExitCodesAndMiseDataDir(t *testing.T) {
	t.Parallel()
	dotHarness := filepath.Join(testkit.RepoRoot(t), "dot_local/bin/executable_dot-harness")
	missingArg := testkit.Run(t, testkit.RunOpts{Timeout: 10 * time.Second}, dotHarness)
	if missingArg.ExitCode != 2 || !strings.Contains(missingArg.Stderr, "usage: dot-harness") {
		t.Fatalf("missing arg = %+v", missingArg)
	}

	tmp := t.TempDir()
	missingTool := testkit.Run(t, testkit.RunOpts{Env: []string{"HOME=" + tmp, "PATH=/usr/bin:/bin"}, Timeout: 10 * time.Second}, dotHarness, "no-such-harness-bin")
	if missingTool.ExitCode != 127 || !strings.Contains(missingTool.Stderr, "command not found") {
		t.Fatalf("missing tool = %+v", missingTool)
	}

	customData := filepath.Join(tmp, "custom-mise")
	testkit.WriteExecutable(t, filepath.Join(customData, "shims/fake-harness"), "#!/bin/sh\nprintf \"%s\\n\" \"$PATH\"\n", 0o755)
	res := testkit.Run(t, testkit.RunOpts{
		Env:     []string{"HOME=" + tmp, "MISE_DATA_DIR=" + customData, "PATH=" + filepath.Join(customData, "installs/tool/1.0/bin") + ":/usr/bin:/bin"},
		Timeout: 10 * time.Second,
	}, dotHarness, "fake-harness")
	if res.ExitCode != 0 {
		t.Fatalf("custom MISE_DATA_DIR failed: %+v", res)
	}
	entries := strings.Split(strings.TrimSpace(res.Stdout), ":")
	if entries[0] != filepath.Join(customData, "shims") {
		t.Fatalf("expected shims first, got %v", entries)
	}
	for _, e := range entries {
		if strings.HasPrefix(e, customData+"/installs/") {
			t.Fatalf("installs dir leaked into PATH: %v", entries)
		}
	}

	binDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dotHarness, filepath.Join(binDir, "dot-harness")); err != nil {
		t.Fatal(err)
	}
	testkit.WriteExecutable(t, filepath.Join(binDir, "agy"), "#!/bin/sh\nprintf \"CHILD=%s\\n\" \"$*\"\n", 0o755)
	root := testkit.RepoRoot(t)
	script := fmt.Sprintf(`set -gx PATH %q /usr/bin /bin; set -p fish_function_path %q; source dot_config/fish/config.fish; agy --version; printf "AFTER=ok\n"`, binDir, filepath.Join(root, "dot_config/fish/functions"))
	fishRes := runFishNoCfg(t, script, fishOpts{env: []string{"HOME=" + tmp, "PATH=/usr/bin:/bin"}, timeout: 10 * time.Second})
	if diff := cmp.Diff([]string{"CHILD=--version", "AFTER=ok"}, splitLines(fishRes.Stdout)); diff != "" {
		t.Fatalf("fish wrapper output mismatch (-want +got):\n%s\nfull result: %+v", diff, fishRes)
	}

	t.Run("executable_path_with_equals", func(t *testing.T) {
		t.Parallel()
		eqDir := filepath.Join(tmp, "dir=1")
		testkit.WriteExecutable(t, filepath.Join(eqDir, "eq-harness"), "#!/bin/sh\nprintf \"OK=%s\\n\" \"$*\"\n", 0o755)
		eqRes := testkit.Run(t, testkit.RunOpts{
			Env:     []string{"HOME=" + tmp, "PATH=" + eqDir + ":/usr/bin:/bin"},
			Timeout: 10 * time.Second,
		}, dotHarness, "eq-harness", "arg1")
		if eqRes.ExitCode != 0 || eqRes.Stdout != "OK=arg1\n" {
			t.Fatalf("dot-harness failed with '=' in binary path: %+v", eqRes)
		}
	})

	t.Run("xdg_data_home_shims", func(t *testing.T) {
		t.Parallel()
		xdgData := filepath.Join(tmp, "xdg-data")
		xdgShims := filepath.Join(xdgData, "mise/shims")
		xdgInstalls := filepath.Join(xdgData, "mise/installs/tool/1.0/bin")
		testkit.WriteExecutable(t, filepath.Join(xdgShims, "xdg-harness"), "#!/bin/sh\nprintf \"%s\\n\" \"$PATH\"\n", 0o755)
		xdgRes := testkit.Run(t, testkit.RunOpts{
			Env:     []string{"HOME=" + tmp, "XDG_DATA_HOME=" + xdgData, "PATH=" + xdgInstalls + ":/usr/bin:/bin"},
			Timeout: 10 * time.Second,
		}, dotHarness, "xdg-harness")
		if xdgRes.ExitCode != 0 {
			t.Fatalf("XDG_DATA_HOME shim resolution failed: %+v", xdgRes)
		}
		got := strings.Split(strings.TrimSpace(xdgRes.Stdout), ":")
		if got[0] != xdgShims || slices.Contains(got, xdgInstalls) {
			t.Fatalf("bad XDG_DATA_HOME PATH: %v", got)
		}
	})

	t.Run("bypasses_mise_shim_via_mise_which", func(t *testing.T) {
		t.Parallel()
		shimData := filepath.Join(tmp, "shim-mise")
		shimDir := filepath.Join(shimData, "shims")
		realDir := filepath.Join(shimData, "installs/copilot/1.0")
		installsLeak := filepath.Join(shimData, "installs/node/22/bin")
		fakeMise := filepath.Join(tmp, "mise-bin/mise")
		realBin := filepath.Join(realDir, "copilot")
		if err := os.MkdirAll(shimDir, 0o755); err != nil {
			t.Fatal(err)
		}
		testkit.WriteExecutable(t, realBin, "#!/bin/sh\nprintf \"BIN=real\\nPATH=%s\\nLOGIN=%s\\nTELEM=%s\\nARGS=%s\\n\" \"$PATH\" \"${COPILOT_DISABLE_LOGIN_SHELL_ENV:-unset}\" \"${COPILOT_TELEMETRY_DISABLED:-unset}\" \"$*\"\n", 0o755)
		miseStub := fmt.Sprintf("#!/bin/sh\nif [ \"$1\" = \"-C\" ] && [ \"$2\" = %q ] && [ \"$3\" = \"which\" ] && [ \"$4\" = \"--\" ] && [ \"$5\" = \"copilot\" ]; then\n  printf '%%s\\n' %q\n  exit 0\nfi\necho \"unexpected mise invocation: $*\" >&2\nexit 1\n", tmp, realBin)
		testkit.WriteExecutable(t, fakeMise, miseStub, 0o755)
		if err := os.Symlink(fakeMise, filepath.Join(shimDir, "copilot")); err != nil {
			t.Fatal(err)
		}
		shimRes := testkit.Run(t, testkit.RunOpts{
			Env:     []string{"HOME=" + tmp, "MISE_DATA_DIR=" + shimData, "PATH=" + installsLeak + ":" + shimDir + ":/usr/bin:/bin"},
			Timeout: 10 * time.Second,
		}, dotHarness, "copilot", "--version")
		if shimRes.ExitCode != 0 {
			t.Fatalf("dot-harness failed to bypass mise shim: %+v", shimRes)
		}
		out := make(map[string]string)
		for _, line := range splitLines(shimRes.Stdout) {
			if k, v, ok := strings.Cut(line, "="); ok {
				out[k] = v
			}
		}
		if out["BIN"] != "real" || out["LOGIN"] != "1" || out["TELEM"] != "true" || out["ARGS"] != "--version" {
			t.Fatalf("unexpected shim bypass output: %v", out)
		}
		gotPath := strings.Split(out["PATH"], ":")
		if gotPath[0] != shimDir || slices.Contains(gotPath, installsLeak) {
			t.Fatalf("shim bypass leaked installs or lost shims-first PATH: %v", gotPath)
		}
	})

	t.Run("preserves_explicit_env_and_deactivates_mise_diff", func(t *testing.T) {
		t.Parallel()
		explicitDir := filepath.Join(tmp, "explicit-bin")
		testkit.WriteExecutable(t, filepath.Join(explicitDir, "env-harness"), "#!/bin/sh\nprintf \"%s|%s|%s|%s|%s\\n\" \"${GOOGLE_WORKSPACE_CLI_CONFIG_DIR:-unset}\" \"${GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE:-unset}\" \"${GOOGLE_WORKSPACE_CLI_TOKEN:-unset}\" \"${GOOGLE_WORKSPACE_CLI_KEYRING_BACKEND:-unset}\" \"${BRAIN_GWS_READONLY:-unset}\"\n", 0o755)
		for _, extra := range [][]string{nil, {"__MISE_SHIM=1"}, {"__MISE_ENV_CACHE_KEY=abc"}} {
			env := append([]string{
				"HOME=" + tmp,
				"PATH=" + explicitDir + ":/usr/bin:/bin",
				"GOOGLE_WORKSPACE_CLI_CONFIG_DIR=" + filepath.Join(tmp, "gws-explicit"),
				"GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE=/tmp/creds.json",
				"GOOGLE_WORKSPACE_CLI_TOKEN=tok-explicit",
				"GOOGLE_WORKSPACE_CLI_KEYRING_BACKEND=file",
				"BRAIN_GWS_READONLY=require",
			}, extra...)
			envRes := testkit.Run(t, testkit.RunOpts{Env: env, Timeout: 10 * time.Second}, dotHarness, "env-harness")
			want := filepath.Join(tmp, "gws-explicit") + "|/tmp/creds.json|tok-explicit|file|require\n"
			if envRes.ExitCode != 0 || envRes.Stdout != want {
				t.Fatalf("dot-harness dropped explicit env (%v): got=%q want=%q res=%+v", extra, envRes.Stdout, want, envRes)
			}
		}

		miseBin, err := exec.LookPath("mise")
		if err != nil {
			t.Skip("mise not on PATH")
		}
		isoHome := t.TempDir()
		repoDir := filepath.Join(isoHome, "repo")
		if err := os.MkdirAll(repoDir, 0o755); err != nil {
			t.Fatal(err)
		}
		repoMise := "[env]\nREPO_CUSTOM = \"from-repo\"\nGOOGLE_WORKSPACE_CLI_CONFIG_DIR = \"/tmp/repo-gws\"\nBRAIN_GWS_READONLY = \"require\"\n"
		if err := os.WriteFile(filepath.Join(repoDir, "mise.toml"), []byte(repoMise), 0o600); err != nil {
			t.Fatal(err)
		}
		isoEnv := []string{
			"HOME=" + isoHome,
			"MISE_CONFIG_DIR=" + filepath.Join(isoHome, "mise-cfg"),
			"MISE_DATA_DIR=" + filepath.Join(isoHome, "mise-data"),
			"MISE_CACHE_DIR=" + filepath.Join(isoHome, "mise-cache"),
			"MISE_STATE_DIR=" + filepath.Join(isoHome, "mise-state"),
			"PATH=" + explicitDir + ":" + filepath.Dir(miseBin) + ":/usr/bin:/bin",
		}
		trustRes := testkit.Run(t, testkit.RunOpts{Env: isoEnv, Timeout: 10 * time.Second}, miseBin, "trust", filepath.Join(repoDir, "mise.toml"))
		if trustRes.ExitCode != 0 {
			t.Fatalf("mise trust failed: %+v", trustRes)
		}
		probe := filepath.Join(explicitDir, "deact-probe")
		testkit.WriteExecutable(t, probe, "#!/bin/sh\nprintf \"%s|%s|%s|%s|%s\\n\" \"${REPO_CUSTOM:-unset}\" \"${GOOGLE_WORKSPACE_CLI_CONFIG_DIR:-unset}\" \"${BRAIN_GWS_READONLY:-unset}\" \"${EXPLICIT_KEEP:-unset}\" \"${__MISE_DIFF:-unset}\"\n", 0o755)
		fishScript := fmt.Sprintf(
			`set -gx EXPLICIT_KEEP stay; mise activate fish | source; cd %q; __mise_env_eval; %q deact-probe`,
			repoDir, dotHarness,
		)
		deactRes := runFishNoCfg(t, fishScript, fishOpts{env: isoEnv, timeout: 15 * time.Second})
		if deactRes.ExitCode != 0 || deactRes.Stdout != "unset|unset|unset|stay|unset\n" {
			t.Fatalf("mise deactivate did not clear repo env cleanly: %+v", deactRes)
		}

		globalCfgDir := filepath.Join(isoHome, "mise-cfg")
		if err := os.MkdirAll(globalCfgDir, 0o755); err != nil {
			t.Fatal(err)
		}
		globalMise := "[env]\nGLOBAL_OPT_OUT = \"1\"\nGLOBAL_OVERRIDDEN = \"from-global\"\n"
		if err := os.WriteFile(filepath.Join(globalCfgDir, "config.toml"), []byte(globalMise), 0o600); err != nil {
			t.Fatal(err)
		}
		trustGlobal := testkit.Run(t, testkit.RunOpts{Env: isoEnv, Timeout: 10 * time.Second}, miseBin, "trust", filepath.Join(globalCfgDir, "config.toml"))
		if trustGlobal.ExitCode != 0 {
			t.Fatalf("mise trust global failed: %+v", trustGlobal)
		}
		globalProbe := filepath.Join(explicitDir, "global-probe")
		testkit.WriteExecutable(t, globalProbe, "#!/bin/sh\nprintf \"%s|%s|%s|%s\\n\" \"${GLOBAL_OPT_OUT:-unset}\" \"${GLOBAL_OVERRIDDEN:-unset}\" \"${REPO_CUSTOM:-unset}\" \"${EXPLICIT_KEEP:-unset}\"\n", 0o755)
		globalScript := fmt.Sprintf(
			`set -gx EXPLICIT_KEEP stay; set -gx GLOBAL_OVERRIDDEN caller; mise activate fish | source; cd %q; __mise_env_eval; %q global-probe`,
			repoDir, dotHarness,
		)
		globalRes := runFishNoCfg(t, globalScript, fishOpts{env: isoEnv, timeout: 15 * time.Second})
		if globalRes.ExitCode != 0 || globalRes.Stdout != "1|caller|unset|stay\n" {
			t.Fatalf("dot-harness did not restore global [env] while stripping repo [env]: %+v", globalRes)
		}

		// Cold launch without __MISE_DIFF (e.g. systemd Remote Control) still exports global [env] defaults without overriding caller env.
		coldRes := testkit.Run(t, testkit.RunOpts{
			Env:     append(slices.Clone(isoEnv), "EXPLICIT_KEEP=stay", "GLOBAL_OVERRIDDEN=caller"),
			Timeout: 15 * time.Second,
		}, dotHarness, "global-probe")
		if coldRes.ExitCode != 0 || coldRes.Stdout != "1|caller|unset|stay\n" {
			t.Fatalf("cold dot-harness launch missed global [env]: %+v", coldRes)
		}

		noMiseRes := testkit.Run(t, testkit.RunOpts{
			Env: []string{
				"HOME=" + tmp,
				"PATH=" + explicitDir + ":/usr/bin:/bin",
				"__MISE_DIFF=eJyr",
			},
			Timeout: 10 * time.Second,
		}, dotHarness, "env-harness")
		if noMiseRes.ExitCode != 127 || !strings.Contains(noMiseRes.Stderr, "mise is required to deactivate mise environment") {
			t.Fatalf("expected fail-closed exit 127 when __MISE_DIFF set without mise: %+v", noMiseRes)
		}
	})
}

func TestShellSecretExportsAreRetired(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	for _, name := range []string{"secrets.fish", "private_secrets.fish"} {
		if _, err := os.Stat(filepath.Join(root, "dot_config/fish/conf.d", name)); err == nil {
			t.Fatalf("retired secret file still exists: %s", name)
		}
	}
	exportRe := regexp.MustCompile(`\bset\s+(?:-{1,2}\w+\s+)*?(?:-\w*x\w*|--export)\s+(?:-{1,2}\w+\s+)*\w*(TOKEN|API_KEY)`)
	err := filepath.WalkDir(filepath.Join(root, "dot_config/fish"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !strings.Contains(filepath.Base(path), ".fish") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if exportRe.Match(data) {
			t.Fatalf("retired token export found in %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestDotFishCompletionsAreDeclarativeAndCompletePaths(t *testing.T) {
	t.Parallel()
	dot := testkit.DotBinary(t)
	tmp := t.TempDir()
	env := cleanFishEnv(t, tmp, "PATH="+filepath.Dir(dot)+":/usr/bin:/bin")

	liveGen := testkit.Run(t, testkit.RunOpts{Timeout: 15 * time.Second}, dot, "completion", "fish")
	if liveGen.ExitCode != 0 || strings.Contains(liveGen.Stdout, "--generate-shell-completion") || !strings.Contains(liveGen.Stdout, "complete -c dot") {
		t.Fatalf("completion fish unexpected: %+v", liveGen)
	}

	queries := []struct {
		name      string
		cmd       string
		want      []string
		forbidden []string
	}{
		{"partial_flag", "dot status --j", []string{"--json"}, nil},
		{"ctx_short", "dot context -p ", []string{"README.md"}, nil},
		{"ctx_proj", "dot context --project ", []string{"README.md"}, nil},
		{"ctx_src", "dot context --source ", []string{"README.md"}, nil},
		{"root_c", "dot -c ", []string{"README.md"}, nil},
		{"root_cfg", "dot --config ", []string{"README.md"}, nil},
		{"sub_c", "dot config -c ", []string{"README.md"}, nil},
		{"sub_cfg", "dot config --config ", []string{"README.md"}, nil},
		{"cmd_trust", "dot trust ", []string{"README.md"}, nil},
		{"cmd_pull", "dot pull ", []string{"README.md"}, nil},
		{"cmd_status", "dot status ", []string{"README.md"}, nil},
		{"cmd_privacy", "dot privacy ", []string{"README.md"}, nil},
		{"flag_nocolor", "dot --no-color trust ", []string{"README.md"}, nil},
		{"flag_c_null", "dot -c /dev/null trust ", []string{"README.md"}, nil},
		{"flag_cfg_eq", "dot --config=/dev/null trust ", []string{"README.md"}, nil},
		{"login", "dot login ", []string{"gcp", "github", "workspace"}, nil},
		{"config_no_files", "dot config ", nil, []string{"README.md"}},
	}
	var script strings.Builder
	script.WriteString("dot completion fish | source\n")
	for _, q := range queries {
		fmt.Fprintf(&script, "echo __Q_%s__\ncomplete -C %q\n", q.name, q.cmd)
	}
	allRes := runFishNoCfg(t, script.String(), fishOpts{env: env, timeout: 15 * time.Second})
	if allRes.ExitCode != 0 {
		t.Fatalf("fish completion queries failed: %+v", allRes)
	}
	sections := make(map[string]string, len(queries))
	var curName string
	var curBuf strings.Builder
	for _, line := range splitLines(allRes.Stdout) {
		if rest, ok := strings.CutPrefix(line, "__Q_"); ok {
			if rest2, ok2 := strings.CutSuffix(rest, "__"); ok2 {
				if curName != "" {
					sections[curName] = curBuf.String()
					curBuf.Reset()
				}
				curName = rest2
				continue
			}
		}
		if curName != "" {
			curBuf.WriteString(line)
			curBuf.WriteByte('\n')
		}
	}
	if curName != "" {
		sections[curName] = curBuf.String()
	}
	for _, q := range queries {
		got := sections[q.name]
		for _, w := range q.want {
			if !strings.Contains(got, w) {
				t.Fatalf("query %s (%q) missing %q in %q", q.name, q.cmd, w, got)
			}
		}
		for _, f := range q.forbidden {
			if strings.Contains(got, f) {
				t.Fatalf("query %s (%q) unexpectedly contained %q in %q", q.name, q.cmd, f, got)
			}
		}
	}

	helpRes := testkit.Run(t, testkit.RunOpts{Timeout: 15 * time.Second}, dot, "--help")
	if helpRes.ExitCode != 0 {
		t.Fatalf("dot --help failed: %+v", helpRes)
	}
	inCommands := false
	var helpSubs []string
	for _, line := range splitLines(helpRes.Stdout) {
		if strings.TrimSpace(line) == "COMMANDS:" {
			inCommands = true
			continue
		}
		if inCommands {
			if !strings.HasPrefix(line, " ") {
				break
			}
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			tok := strings.TrimRight(fields[0], ",")
			if tok != "help" {
				helpSubs = append(helpSubs, tok)
			}
		}
	}
	if len(helpSubs) == 0 {
		t.Fatal("expected top-level subcommands in dot --help")
	}
	for _, sub := range helpSubs {
		if !strings.Contains(liveGen.Stdout, " -a "+sub+" -d ") {
			t.Fatalf("subcommand %q missing from declarative Fish completions:\n%s", sub, liveGen.Stdout)
		}
	}
}
