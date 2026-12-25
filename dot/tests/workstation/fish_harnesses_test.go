package workstation_test

import (
	"fmt"
	"io/fs"
	"os"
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
				`printf "COPILOT_DISABLE_DESKTOP_NOTIFICATIONS=%s\n" "${COPILOT_DISABLE_DESKTOP_NOTIFICATIONS:-unset}"` + "\n" +
				`printf "ARGS=%s\n" "$*"` + "\n"
			testkit.WriteExecutable(t, filepath.Join(other, wrapper), stub, 0o755)

			script := fmt.Sprintf(
				`set -gx PATH %q %q %q %q /usr/bin /bin; `+
					`set -gx MISE_SHELL fish; set -gx __MISE_DIFF eJyr; `+
					`set -gx GOOGLE_WORKSPACE_CLI_CONFIG_DIR %q; `+
					`set -gx BRAIN_GWS_READONLY require; `+
					`source dot_config/fish/config.fish; %s --version; `+
					`printf "AFTER_PATH=%%s\n" (string join : -- $PATH); `+
					`printf "AFTER_MISE_SHELL=%%s\n" "$MISE_SHELL"; `+
					`printf "AFTER_GWS_DIR=%%s\n" "$GOOGLE_WORKSPACE_CLI_CONFIG_DIR"; `+
					`printf "AFTER_GWS_RO=%%s\n" "$BRAIN_GWS_READONLY"; `+
					`printf "AFTER_COPILOT_NOTIFY=%%s\n" "$COPILOT_DISABLE_DESKTOP_NOTIFICATIONS"`+"\n",
				installs, binDir, other, shims, filepath.Join(tmp, "gws-personal"), wrapper,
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
				"GOOGLE_WORKSPACE_CLI_CONFIG_DIR": "unset",
				"BRAIN_GWS_READONLY":              "unset",
				"ARGS":                            "--version",
				"AFTER_MISE_SHELL":                "fish",
				"AFTER_GWS_DIR":                   filepath.Join(tmp, "gws-personal"),
				"AFTER_GWS_RO":                    "require",
				"AFTER_COPILOT_NOTIFY":            "",
			} {
				if lines[k] != want {
					t.Fatalf("%s = %q, want %q", k, lines[k], want)
				}
			}
			if !slices.Contains(strings.Split(lines["AFTER_PATH"], ":"), installs) {
				t.Fatalf("parent PATH lost installs dir: %q", lines["AFTER_PATH"])
			}
			if wrapper == "copilot" && lines["COPILOT_DISABLE_DESKTOP_NOTIFICATIONS"] != "unset" {
				t.Fatalf("unexpected copilot notifications default: %q", lines["COPILOT_DISABLE_DESKTOP_NOTIFICATIONS"])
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
	script := fmt.Sprintf(`set -gx PATH %q /usr/bin /bin; source dot_config/fish/config.fish; agy --version; printf "AFTER=ok\n"`, binDir)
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

	t.Run("preserves_explicit_gws_env_without_mise_shell", func(t *testing.T) {
		t.Parallel()
		explicitDir := filepath.Join(tmp, "explicit-bin")
		testkit.WriteExecutable(t, filepath.Join(explicitDir, "env-harness"), "#!/bin/sh\nprintf \"%s|%s|%s|%s|%s\\n\" \"${GOOGLE_WORKSPACE_CLI_CONFIG_DIR:-unset}\" \"${GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE:-unset}\" \"${GOOGLE_WORKSPACE_CLI_TOKEN:-unset}\" \"${GOOGLE_WORKSPACE_CLI_KEYRING_BACKEND:-unset}\" \"${BRAIN_GWS_READONLY:-unset}\"\n", 0o755)
		envRes := testkit.Run(t, testkit.RunOpts{
			Env: []string{
				"HOME=" + tmp,
				"PATH=" + explicitDir + ":/usr/bin:/bin",
				"GOOGLE_WORKSPACE_CLI_CONFIG_DIR=" + filepath.Join(tmp, "gws-explicit"),
				"GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE=/tmp/creds.json",
				"GOOGLE_WORKSPACE_CLI_TOKEN=tok-explicit",
				"GOOGLE_WORKSPACE_CLI_KEYRING_BACKEND=file",
				"BRAIN_GWS_READONLY=require",
			},
			Timeout: 10 * time.Second,
		}, dotHarness, "env-harness")
		want := filepath.Join(tmp, "gws-explicit") + "|/tmp/creds.json|tok-explicit|file|require\n"
		if envRes.ExitCode != 0 || envRes.Stdout != want {
			t.Fatalf("dot-harness dropped explicit gws env: got=%q want=%q res=%+v", envRes.Stdout, want, envRes)
		}

		for _, marker := range []string{"__MISE_SHIM=1", "__MISE_ENV_CACHE_KEY=abc"} {
			strippedRes := testkit.Run(t, testkit.RunOpts{
				Env: []string{
					"HOME=" + tmp,
					"PATH=" + explicitDir + ":/usr/bin:/bin",
					marker,
					"GOOGLE_WORKSPACE_CLI_CONFIG_DIR=" + filepath.Join(tmp, "gws-repo-a"),
					"GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE=/tmp/repo-a.json",
					"GOOGLE_WORKSPACE_CLI_TOKEN=tok-repo-a",
					"GOOGLE_WORKSPACE_CLI_KEYRING_BACKEND=file",
					"BRAIN_GWS_READONLY=require",
				},
				Timeout: 10 * time.Second,
			}, dotHarness, "env-harness")
			if strippedRes.ExitCode != 0 || strippedRes.Stdout != "unset|unset|unset|unset|unset\n" {
				t.Fatalf("dot-harness failed to strip all gws env under %s: got=%q res=%+v", marker, strippedRes.Stdout, strippedRes)
			}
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

	prefixRes := runFishNoCfg(t, `dot completion fish | source; complete -C "dot status --j"`, fishOpts{env: env, timeout: 10 * time.Second})
	if prefixRes.ExitCode != 0 || !strings.Contains(prefixRes.Stdout, "--json") {
		t.Fatalf("partial flag completion failed: %+v", prefixRes)
	}
	for _, flag := range []string{"-p", "--project", "--source"} {
		res := runFishNoCfg(t, fmt.Sprintf(`dot completion fish | source; complete -C "dot context %s "`, flag), fishOpts{env: env, timeout: 10 * time.Second})
		if res.ExitCode != 0 || !strings.Contains(res.Stdout, "README.md") {
			t.Fatalf("flag %s completion failed: %+v", flag, res)
		}
	}
	for _, prefix := range []string{"dot -c ", "dot --config ", "dot config -c ", "dot config --config "} {
		res := runFishNoCfg(t, fmt.Sprintf(`dot completion fish | source; complete -C %q`, prefix), fishOpts{env: env, timeout: 10 * time.Second})
		if res.ExitCode != 0 || !strings.Contains(res.Stdout, "README.md") {
			t.Fatalf("prefix %q completion failed: %+v", prefix, res)
		}
	}
	for _, cmd := range []string{"trust", "pull", "status", "privacy"} {
		res := runFishNoCfg(t, fmt.Sprintf(`dot completion fish | source; complete -C "dot %s "`, cmd), fishOpts{env: env, timeout: 10 * time.Second})
		if res.ExitCode != 0 || !strings.Contains(res.Stdout, "README.md") {
			t.Fatalf("cmd %s completion failed: %+v", cmd, res)
		}
	}
	for _, prefix := range []string{"dot --no-color trust ", "dot -c /dev/null trust ", "dot --config=/dev/null trust "} {
		res := runFishNoCfg(t, fmt.Sprintf(`dot completion fish | source; complete -C %q`, prefix), fishOpts{env: env, timeout: 10 * time.Second})
		if res.ExitCode != 0 || !strings.Contains(res.Stdout, "README.md") {
			t.Fatalf("prefix %q completion failed: %+v", prefix, res)
		}
	}
	loginRes := runFishNoCfg(t, `dot completion fish | source; complete -C "dot login "`, fishOpts{env: env, timeout: 10 * time.Second})
	if loginRes.ExitCode != 0 {
		t.Fatalf("login completion failed: %+v", loginRes)
	}
	for _, provider := range []string{"gcp", "github", "workspace"} {
		if !strings.Contains(loginRes.Stdout, provider) {
			t.Fatalf("login provider %q missing from %q", provider, loginRes.Stdout)
		}
	}
	cfgRes := runFishNoCfg(t, `dot completion fish | source; complete -C "dot config "`, fishOpts{env: env, timeout: 10 * time.Second})
	if cfgRes.ExitCode != 0 || strings.Contains(cfgRes.Stdout, "README.md") {
		t.Fatalf("config completion must suppress files: %+v", cfgRes)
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
