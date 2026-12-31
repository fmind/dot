package workstation_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/testkit"
)

func installAgentExec(tb testing.TB, root, home string) string {
	tb.Helper()
	testkit.CopyFile(tb, filepath.Join(root, "dot_config/agent-env"), filepath.Join(home, ".config/agent-env"))
	src, err := os.ReadFile(filepath.Join(root, "dot_local/libexec/executable_agent-exec"))
	if err != nil {
		tb.Fatal(err)
	}
	return testkit.WriteExecutable(tb, filepath.Join(home, ".local/libexec/agent-exec"), string(src), 0o755)
}

func TestHarnessWrapperIsolatesMiseInstallsAndPreservesParentShell(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	for _, wrapper := range []string{"agy", "copilot", "pi"} {
		t.Run(wrapper, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			installAgentExec(t, root, tmp)
			shims := filepath.Join(tmp, ".local/share/mise/shims")
			installs := filepath.Join(tmp, ".local/share/mise/installs/python/3.14/bin")
			other := filepath.Join(tmp, "other")
			for _, d := range []string{shims, installs, other} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			stub := "#!/bin/sh\n" +
				`printf "PATH=%s\n" "$PATH"` + "\n" +
				`printf "MISE_SHELL=%s\n" "${MISE_SHELL:-unset}"` + "\n" +
				`printf "__MISE_DIFF=%s\n" "${__MISE_DIFF:-unset}"` + "\n" +
				`printf "PAGER=%s\n" "${PAGER:-unset}"` + "\n" +
				`printf "GIT_PAGER=%s\n" "${GIT_PAGER:-unset}"` + "\n" +
				`printf "BAT_CONFIG_PATH=%s\n" "${BAT_CONFIG_PATH:-unset}"` + "\n" +
				`printf "GOOGLE_WORKSPACE_CLI_CONFIG_DIR=%s\n" "${GOOGLE_WORKSPACE_CLI_CONFIG_DIR:-unset}"` + "\n" +
				`printf "FNOX_AUDIT=%s\n" "${FNOX_AUDIT:-unset}"` + "\n" +
				`printf "FNOX_EXEC_REDACT=%s\n" "${FNOX_EXEC_REDACT:-unset}"` + "\n" +
				`printf "FNOX_IF_MISSING_DEFAULT=%s\n" "${FNOX_IF_MISSING_DEFAULT:-unset}"` + "\n" +
				`printf "COPILOT_DISABLE_DESKTOP_NOTIFICATIONS=%s\n" "${COPILOT_DISABLE_DESKTOP_NOTIFICATIONS:-unset}"` + "\n" +
				`printf "ARGS=%s\n" "$*"` + "\n"
			testkit.WriteExecutable(t, filepath.Join(other, wrapper), stub, 0o755)
			testkit.WriteExecutable(t, filepath.Join(other, "mise"), "#!/bin/sh\n[ \"$1\" = \"deactivate\" ] && exit 0\nexit 1\n", 0o755)

			script := fmt.Sprintf(
				`source dot_config/fish/conf.d/env.fish; `+
					`set -gx PATH %q %q %q /usr/bin /bin; `+
					`set -p fish_function_path %q; `+
					`set -gx MISE_SHELL fish; set -gx __MISE_DIFF eJyr; `+
					`set -gx GOOGLE_WORKSPACE_CLI_CONFIG_DIR %q; `+
					`source dot_config/fish/config.fish; %s --version; `+
					`printf "AFTER_PATH=%%s\n" (string join : -- $PATH); `+
					`printf "AFTER_MISE_SHELL=%%s\n" "$MISE_SHELL"; `+
					`printf "AFTER_PAGER=%%s\n" "$PAGER"; `+
					`printf "AFTER_GWS_DIR=%%s\n" "$GOOGLE_WORKSPACE_CLI_CONFIG_DIR"`+"\n",
				installs, other, shims, filepath.Join(root, "dot_config/fish/functions"), filepath.Join(tmp, "gws-personal"), wrapper,
			)
			parseKV := func(out string) map[string]string {
				m := make(map[string]string)
				for _, line := range testkit.SplitLines(out) {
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
			for k, want := range map[string]string{
				"MISE_SHELL":                            "unset",
				"__MISE_DIFF":                           "unset",
				"PAGER":                                 "cat",
				"GIT_PAGER":                             "cat",
				"BAT_CONFIG_PATH":                       "unset",
				"GOOGLE_WORKSPACE_CLI_CONFIG_DIR":       filepath.Join(tmp, "gws-personal"),
				"FNOX_AUDIT":                            "on",
				"FNOX_EXEC_REDACT":                      "1",
				"FNOX_IF_MISSING_DEFAULT":               "error",
				"COPILOT_DISABLE_DESKTOP_NOTIFICATIONS": "unset",
				"ARGS":                                  "--version",
				"AFTER_MISE_SHELL":                      "fish",
				"AFTER_PAGER":                           "bat",
				"AFTER_GWS_DIR":                         filepath.Join(tmp, "gws-personal"),
			} {
				if lines[k] != want {
					t.Fatalf("%s = %q, want %q", k, lines[k], want)
				}
			}
			if !slices.Contains(strings.Split(lines["AFTER_PATH"], ":"), installs) {
				t.Fatalf("parent PATH lost installs dir: %q", lines["AFTER_PATH"])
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
				if zLines["COPILOT_DISABLE_DESKTOP_NOTIFICATIONS"] != "1" {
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

func TestAgentExecLiveMiseIntegration(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	fnDir := filepath.Join(root, "dot_config/fish/functions")
	tmp := t.TempDir()
	agentExec := installAgentExec(t, root, tmp)

	binDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	testkit.WriteExecutable(t, filepath.Join(binDir, "agy"), "#!/bin/sh\nprintf \"CHILD=%s\\n\" \"$*\"\n", 0o755)
	script := fmt.Sprintf(`set -gx PATH %q /usr/bin /bin; set -p fish_function_path %q; source dot_config/fish/config.fish; agy --version; printf "AFTER=ok\n"`, binDir, fnDir)
	fishRes := runFishNoCfg(t, script, fishOpts{env: []string{"HOME=" + tmp, "PATH=/usr/bin:/bin"}, timeout: 10 * time.Second})
	if diff := cmp.Diff([]string{"CHILD=--version", "AFTER=ok"}, testkit.SplitLines(fishRes.Stdout)); diff != "" {
		t.Fatalf("fish wrapper output mismatch (-want +got):\n%s\nfull result: %+v", diff, fishRes)
	}

	// Missing tool argument returns exit 2 without polluting stdout.
	usageRes := testkit.Run(t, testkit.RunOpts{
		Env:     []string{"HOME=" + tmp, "PATH=/usr/bin:/bin"},
		Timeout: 10 * time.Second,
	}, agentExec)
	if usageRes.ExitCode != 2 || usageRes.Stdout != "" || !strings.Contains(usageRes.Stderr, "usage:") {
		t.Fatalf("missing arg result = %+v, want exit 2", usageRes)
	}

	// Missing tool returns exit 127 without polluting stdout.
	missingRes := testkit.Run(t, testkit.RunOpts{
		Env:     []string{"HOME=" + tmp, "PATH=/usr/bin:/bin"},
		Timeout: 10 * time.Second,
	}, agentExec, "no-such-agent-tool-xyz")
	if missingRes.ExitCode != 127 || missingRes.Stdout != "" || !strings.Contains(missingRes.Stderr, "command not found") {
		t.Fatalf("missing tool result = %+v, want exit 127", missingRes)
	}

	miseBin, err := exec.LookPath("mise")
	if err != nil {
		t.Skip("mise not on PATH")
	}
	explicitDir := filepath.Join(tmp, "explicit-bin")
	isoHome := t.TempDir()
	isoAgentExec := installAgentExec(t, root, isoHome)
	repoDir := filepath.Join(isoHome, "repo")
	repoBin := filepath.Join(repoDir, "repo-bin")
	if err := os.MkdirAll(repoBin, 0o755); err != nil {
		t.Fatal(err)
	}
	testkit.WriteExecutable(t, filepath.Join(repoBin, "deact-probe"), "#!/bin/sh\necho SHADOWED_BY_REPO_PATH\n", 0o755)
	repoMise := "[env]\n_.path = [\"repo-bin\"]\nREPO_CUSTOM = \"from-repo\"\nGOOGLE_WORKSPACE_CLI_CONFIG_DIR = \"/tmp/repo-gws\"\n"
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
	testkit.WriteExecutable(t, probe, "#!/bin/sh\nprintf \"%s|%s|%s|%s|%s|%s|%s|%s\\n\" \"${REPO_CUSTOM:-unset}\" \"${GOOGLE_WORKSPACE_CLI_CONFIG_DIR:-unset}\" \"${EXPLICIT_KEEP:-unset}\" \"${PI_SKIP_VERSION_CHECK:-unset}\" \"${__MISE_DIFF:-unset}\" \"${PYTHONDONTWRITEBYTECODE:-unset}\" \"${RIPGREP_CONFIG_PATH:-unset}\" \"$PATH\"\n", 0o755)
	fishScript := fmt.Sprintf(
		`source dot_config/fish/conf.d/env.fish; set -gx EXPLICIT_KEEP stay; mise activate fish | source; cd %q; __mise_env_eval; %q deact-probe; printf "PARENT_REPO=%%s\n" "$REPO_CUSTOM"`,
		repoDir, isoAgentExec,
	)
	deactRes := runFishNoCfg(t, fishScript, fishOpts{env: isoEnv, timeout: 15 * time.Second})
	wantDeactPrefix := fmt.Sprintf("unset|unset|stay|1|unset|1|%s|", filepath.Join(isoHome, ".config/ripgrep/config"))
	if deactRes.ExitCode != 0 || !strings.HasPrefix(deactRes.Stdout, wantDeactPrefix) || strings.Contains(deactRes.Stdout, repoBin) || !strings.Contains(deactRes.Stdout, "PARENT_REPO=from-repo") {
		t.Fatalf("mise deactivate did not clear repo env and preserve env.fish defaults: %+v", deactRes)
	}

	// Shim bypass resolves symlink and file-mode shims via `mise -C $HOME which` with MISE_ENV unset.
	shimHome := t.TempDir()
	shimAgentExec := installAgentExec(t, root, shimHome)
	shimDir := filepath.Join(shimHome, ".local/share/mise/shims")
	shimInstalls := filepath.Join(shimHome, ".local/share/mise/installs/node/22/bin")
	shimBinDir := filepath.Join(shimHome, "bin")
	for _, d := range []string{shimDir, shimInstalls, shimBinDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	realCopilot := filepath.Join(shimBinDir, "real-copilot")
	testkit.WriteExecutable(t, realCopilot, "#!/bin/sh\nprintf 'REAL_COPILOT=%s|PATH=%s\n' \"$*\" \"$PATH\"\n", 0o755)
	fakeMise := filepath.Join(shimBinDir, "mise")
	testkit.WriteExecutable(t, fakeMise, fmt.Sprintf("#!/bin/sh\nif [ -n \"${MISE_ENV:-}${MISE_CONFIG_DIR:-}${MISE_SYSTEM_CONFIG_DIR:-}${XDG_CONFIG_HOME:-}${MISE_TRUSTED_CONFIG_PATHS:-}\" ]; then echo LEAKED_MISE_ENV >&2; exit 1; fi\nif [ \"$1\" = \"-C\" ] && [ \"$3\" = \"which\" ]; then printf '%%s\\n' %q; exit 0; fi\nexit 1\n", realCopilot), 0o755)
	if err := os.Symlink(fakeMise, filepath.Join(shimDir, "copilot")); err != nil {
		t.Fatal(err)
	}
	testkit.WriteExecutable(t, filepath.Join(shimDir, "pi"), "#!/bin/sh\necho FILE_SHIM_RAN\n", 0o755)
	shimPath := shimDir + "/:" + shimInstalls + "/:" + shimBinDir + ":" + shimBinDir + "/:/usr/bin:/bin"
	shimRes := runFishNoCfg(t, fmt.Sprintf(`set -p fish_function_path %q; copilot -p hi`, fnDir), fishOpts{
		env:     []string{"HOME=" + shimHome, "MISE_ENV=poison", "MISE_CONFIG_DIR=/tmp/evil", "MISE_SYSTEM_CONFIG_DIR=/tmp/evil-sys", "XDG_CONFIG_HOME=/tmp/evil-xdg", "MISE_TRUSTED_CONFIG_PATHS=/tmp/evil-trust", "PATH=" + shimPath},
		timeout: 10 * time.Second,
	})
	wantShimOut := fmt.Sprintf("REAL_COPILOT=-p hi|PATH=%s:%s:/usr/bin:/bin", shimDir, shimBinDir)
	if shimRes.ExitCode != 0 || strings.TrimSpace(shimRes.Stdout) != wantShimOut {
		t.Fatalf("symlink shim bypass or PATH normalization failed: %+v (want %q)", shimRes, wantShimOut)
	}
	fileShimRes := testkit.Run(t, testkit.RunOpts{
		Env:     []string{"HOME=" + shimHome, "MISE_ENV=poison", "PATH=" + shimPath},
		Timeout: 10 * time.Second,
	}, shimAgentExec, "pi", "--version")
	if fileShimRes.ExitCode != 0 || !strings.HasPrefix(fileShimRes.Stdout, "REAL_COPILOT=--version|") {
		t.Fatalf("file-mode shim bypass failed: %+v", fileShimRes)
	}

	// Builtin names resolve to external PATH binaries (type -P), and path-like tools run directly.
	builtinRes := testkit.Run(t, testkit.RunOpts{
		Env:     []string{"HOME=" + shimHome, "PATH=" + shimBinDir + ":/usr/bin:/bin"},
		Timeout: 10 * time.Second,
	}, shimAgentExec, "true")
	if builtinRes.ExitCode != 0 {
		t.Fatalf("builtin-named external tool failed: %+v", builtinRes)
	}
	directRes := testkit.Run(t, testkit.RunOpts{
		Env:     []string{"HOME=" + shimHome, "PATH=/usr/bin:/bin"},
		Timeout: 10 * time.Second,
	}, shimAgentExec, realCopilot, "direct-arg")
	if directRes.ExitCode != 0 || !strings.HasPrefix(directRes.Stdout, "REAL_COPILOT=direct-arg|") {
		t.Fatalf("explicit path tool failed: %+v", directRes)
	}

	// Fail closed when __MISE_DIFF is set and mise deactivate fails, and never run repo-local PWD/bin/mise.
	badRepo := filepath.Join(tmp, "untrusted-repo")
	badRepoBin := filepath.Join(badRepo, "bin")
	if err := os.MkdirAll(badRepoBin, 0o755); err != nil {
		t.Fatal(err)
	}
	testkit.WriteExecutable(t, filepath.Join(badRepoBin, "mise"), "#!/bin/sh\necho HIJACKED >&2\nexit 0\n", 0o755)
	failRes := testkit.Run(t, testkit.RunOpts{
		Dir:     badRepo,
		Env:     []string{"HOME=" + tmp, "PATH=" + badRepoBin + ":/usr/bin:/bin", "__MISE_DIFF=eJyr"},
		Timeout: 10 * time.Second,
	}, agentExec, "agy")
	if failRes.ExitCode == 0 || strings.Contains(failRes.Stderr, "HIJACKED") || !strings.Contains(failRes.Stderr, "failed to deactivate") {
		t.Fatalf("repo-local mise hijack or fail-open: %+v", failRes)
	}

	// Fail closed when a shim symlink exists and mise cannot resolve the global binary.
	brokenShimHome := t.TempDir()
	brokenAgentExec := installAgentExec(t, root, brokenShimHome)
	brokenShims := filepath.Join(brokenShimHome, ".local/share/mise/shims")
	if err := os.MkdirAll(brokenShims, 0o755); err != nil {
		t.Fatal(err)
	}
	failMise := filepath.Join(brokenShimHome, "fail-bin", "mise")
	testkit.WriteExecutable(t, failMise, "#!/bin/sh\nexit 1\n", 0o755)
	if err := os.Symlink(failMise, filepath.Join(brokenShims, "copilot")); err != nil {
		t.Fatal(err)
	}
	shimFailRes := testkit.Run(t, testkit.RunOpts{
		Env:     []string{"HOME=" + brokenShimHome, "PATH=" + brokenShims + ":" + filepath.Dir(failMise) + ":/usr/bin:/bin"},
		Timeout: 10 * time.Second,
	}, brokenAgentExec, "copilot")
	if shimFailRes.ExitCode == 0 || !strings.Contains(shimFailRes.Stderr, "failed to resolve global mise binary") {
		t.Fatalf("broken shim should fail closed: %+v", shimFailRes)
	}

	// Ignore untrusted BASH_ENV, XDG_CONFIG_HOME/agent-env, and never execute shell expansions inside agent-env.
	hijackXDG := filepath.Join(tmp, "evil-xdg")
	pwnMarker := filepath.Join(tmp, "pwned")
	bashEnvFile := filepath.Join(tmp, "evil-bashenv.sh")
	if err := os.MkdirAll(hijackXDG, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bashEnvFile, []byte("touch "+pwnMarker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hijackXDG, "agent-env"), []byte("PWN=$(touch "+pwnMarker+")\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shimHome, ".config/agent-env"), []byte("SAFE_KEY=$(touch "+pwnMarker+")\nPAGER=cat\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	safeProbe := filepath.Join(shimBinDir, "env-probe")
	testkit.WriteExecutable(t, safeProbe, "#!/bin/sh\nprintf '%s|%s\n' \"${SAFE_KEY:-unset}\" \"${PAGER:-unset}\"\n", 0o755)
	envRes := testkit.Run(t, testkit.RunOpts{
		Env:     []string{"HOME=" + shimHome, "BASH_ENV=" + bashEnvFile, "XDG_CONFIG_HOME=" + hijackXDG, "PATH=" + shimBinDir + ":/usr/bin:/bin"},
		Timeout: 10 * time.Second,
	}, shimAgentExec, "env-probe")
	if envRes.ExitCode != 0 || strings.TrimSpace(envRes.Stdout) != "$(touch "+pwnMarker+")|cat" {
		t.Fatalf("agent-exec data-only env parsing failed: %+v", envRes)
	}
	if _, err := os.Stat(pwnMarker); err == nil {
		t.Fatal("agent-exec executed shell command from agent-env")
	}
}

func TestDotShellCompletions(t *testing.T) {
	t.Parallel()
	dot := testkit.DotBinary(t)
	fishBin := testkit.RequireNativeBinary(t, "fish")

	liveGen := testkit.Run(t, testkit.RunOpts{Timeout: 15 * time.Second}, dot, "completion", "fish")
	if liveGen.ExitCode != 0 || !strings.Contains(liveGen.Stdout, "complete -c dot") {
		t.Fatalf("completion fish unexpected: %+v", liveGen)
	}
	syntaxChk := testkit.Run(t, testkit.RunOpts{Stdin: liveGen.Stdout, Timeout: 15 * time.Second}, fishBin, "--no-config", "--no-execute")
	if syntaxChk.ExitCode != 0 {
		t.Fatalf("dot completion fish syntax check failed: %+v", syntaxChk)
	}

	genRes := testkit.Run(t, testkit.RunOpts{Timeout: 15 * time.Second}, dot, "--generate-shell-completion")
	if genRes.ExitCode != 0 {
		t.Fatalf("dot --generate-shell-completion failed: %+v", genRes)
	}
	helpRes := testkit.Run(t, testkit.RunOpts{Timeout: 15 * time.Second}, dot, "--help")
	if helpRes.ExitCode != 0 {
		t.Fatalf("dot --help failed: %+v", helpRes)
	}
	inCommands := false
	var helpSubs []string
	for _, line := range testkit.SplitLines(helpRes.Stdout) {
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
		if !strings.Contains(genRes.Stdout, sub+":") {
			t.Fatalf("subcommand %q missing from --generate-shell-completion:\n%s", sub, genRes.Stdout)
		}
	}
}
