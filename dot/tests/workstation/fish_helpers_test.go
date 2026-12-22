package workstation_test

import (
	"os"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/testkit"
)

var fishGuardedEnvVars = []string{
	"ANTIGRAVITY_AGENT",
	"CI",
	"COPILOT_CLI",
	"NVIM",
	"PI_CODING_AGENT",
	"SSH_CLIENT",
	"SSH_CONNECTION",
	"SSH_TTY",
	"TERM",
	"TERM_PROGRAM",
	"TMUX",
	"XDG_CACHE_HOME",
	"XDG_CONFIG_HOME",
	"ZELLIJ",
}

func fishBin(tb testing.TB) string {
	tb.Helper()
	if p, ok := testkit.NativeBinary("fish"); ok {
		return p
	}
	return "fish"
}

func cleanFishEnv(tb testing.TB, home string, extra ...string) []string {
	tb.Helper()
	env := testkit.EnvWithout(testkit.BaseEnv(tb, home), fishGuardedEnvVars...)
	args := make([]string, 0, len(extra)+2)
	args = append(args, "HOME="+home, "TERM=xterm-256color")
	args = append(args, extra...)
	return testkit.EnvWith(env, args...)
}

type fishOpts struct {
	cwd         string
	env         []string
	interactive bool
	noConfig    bool
	timeout     time.Duration
}

func runFish(tb testing.TB, command string, opts fishOpts) testkit.Result {
	tb.Helper()
	cwd := opts.cwd
	if cwd == "" {
		cwd = testkit.RepoRoot(tb)
	}
	timeout := opts.timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	argv := make([]string, 0, 5)
	if opts.noConfig {
		argv = append(argv, "--no-config")
	}
	if opts.interactive {
		argv = append(argv, "--interactive")
	}
	argv = append(argv, "--command", command)
	return testkit.Run(tb, testkit.RunOpts{Dir: cwd, Env: opts.env, Timeout: timeout}, fishBin(tb), argv...)
}

func runFishNoCfg(tb testing.TB, command string, opts fishOpts) testkit.Result {
	tb.Helper()
	opts.noConfig = true
	return runFish(tb, command, opts)
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	start := 0
	for i := range len(s) {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

func shellSingleQuote(s string) string {
	out := make([]byte, 0, len(s)+2)
	out = append(out, '\'')
	for i := range len(s) {
		if s[i] == '\'' {
			out = append(out, '\'', '\\', '\'', '\'')
		} else {
			out = append(out, s[i])
		}
	}
	out = append(out, '\'')
	return string(out)
}

func readFileLines(tb testing.TB, path string) []string {
	tb.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		tb.Fatal(err)
	}
	return splitLines(string(data))
}
