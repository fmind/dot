package workstation_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestFishAliasesLoadWithoutErrors(t *testing.T) {
	t.Parallel()
	res := runFishNoCfg(t, "source dot_config/fish/conf.d/aliases.fish; or exit 1; abbr --list", fishOpts{
		interactive: true,
		timeout:     10 * time.Second,
	})
	if res.Stderr != "" || res.ExitCode != 0 || len(testkit.SplitLines(res.Stdout)) == 0 {
		t.Fatalf("aliases failed: exit=%d stderr=%q stdout=%q", res.ExitCode, res.Stderr, res.Stdout)
	}
}

func TestFishPathsKeepHomebrewAheadOfUsrLocal(t *testing.T) {
	t.Parallel()
	usrLocal := "/usr/local/bin"
	if _, err := os.Stat(usrLocal); err != nil {
		t.Skip("/usr/local/bin is required")
	}

	t.Run("rootless-user-homebrew", func(t *testing.T) {
		t.Parallel()
		tmp := testkit.RealTempDir(t)
		userBrew := filepath.Join(tmp, "homebrew", "bin")
		localBin := filepath.Join(tmp, ".local", "bin")
		for _, d := range []string{userBrew, localBin} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		res := runFish(t, "source dot_config/fish/conf.d/env.fish; string join \\n -- $PATH", fishOpts{
			env: []string{
				"HOME=" + tmp,
				"PATH=" + usrLocal + ":/usr/bin:/bin",
				"XDG_CONFIG_HOME=" + filepath.Join(tmp, ".config"),
			},
			noConfig: false,
			timeout:  10 * time.Second,
		})
		if res.ExitCode != 0 {
			t.Fatalf("env.fish failed: %s", res.Stderr)
		}
		paths := testkit.SplitLines(res.Stdout)
		li, hi, ui := slices.Index(paths, localBin), slices.Index(paths, userBrew), slices.Index(paths, usrLocal)
		if li < 0 || hi < 0 || ui < 0 || li >= hi || hi >= ui {
			t.Fatalf("expected %s before %s before %s in %v", localBin, userBrew, usrLocal, paths)
		}
	})

	if runtime.GOOS == "darwin" {
		if _, err := os.Stat("/opt/homebrew/bin"); err == nil {
			t.Run("opt-homebrew", func(t *testing.T) {
				t.Parallel()
				tmp := t.TempDir()
				homebrew := "/opt/homebrew/bin"
				res := runFish(t, "source dot_config/fish/conf.d/env.fish; string join \\n -- $PATH", fishOpts{
					env: testkit.EnvWith(os.Environ(),
						"PATH="+usrLocal+":/usr/bin:/bin:"+homebrew,
						"XDG_CONFIG_HOME="+tmp,
					),
					noConfig: false,
					timeout:  10 * time.Second,
				})
				if res.ExitCode != 0 {
					t.Fatalf("env.fish failed: %s", res.Stderr)
				}
				paths := testkit.SplitLines(res.Stdout)
				hi, ui := slices.Index(paths, homebrew), slices.Index(paths, usrLocal)
				if hi < 0 || ui < 0 || hi >= ui {
					t.Fatalf("expected %s before %s in %v", homebrew, usrLocal, paths)
				}
			})
		}
	}
}

func TestPluginsRunsLiveInteractiveInit(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	calls := filepath.Join(tmp, "calls")
	for _, name := range []string{"mise", "fzf", "atuin", "starship", "zoxide", "carapace"} {
		script := fmt.Sprintf("#!/bin/sh\nprintf \"%%s %%s\\n\" %q \"$*\" >> \"$PLUGIN_TEST_CALLS\"\nprintf \"set -g stub_%s live\\n\"\n", name, name)
		testkit.WriteExecutable(t, filepath.Join(binDir, name), script, 0o755)
	}
	env := cleanFishEnv(t, tmp, "PLUGIN_TEST_CALLS="+calls, "ZELLIJ=0")
	cmd := fmt.Sprintf("set -gx PATH %q $PATH; source dot_config/fish/config.fish; printf \"mise=%%s atuin=%%s fzf=%%s starship=%%s zoxide=%%s carapace=%%s\\n\" \"$stub_mise\" \"$stub_atuin\" \"$stub_fzf\" \"$stub_starship\" \"$stub_zoxide\" \"$stub_carapace\"", binDir)
	res := runFishNoCfg(t, cmd, fishOpts{env: env, interactive: true, timeout: 30 * time.Second})
	if res.ExitCode != 0 || res.Stderr != "" {
		t.Fatalf("plugins init failed: %+v", res)
	}
	if strings.TrimSpace(res.Stdout) != "mise=live atuin=live fzf=live starship=live zoxide=live carapace=live" {
		t.Fatalf("stdout = %q", res.Stdout)
	}
	wantCalls := []string{
		"mise activate fish",
		"fzf --fish",
		"atuin init fish",
		"starship init fish --print-full-init",
		"zoxide init fish",
		"carapace _carapace fish",
	}
	if diff := cmp.Diff(wantCalls, readFileLines(t, calls)); diff != "" {
		t.Fatalf("calls mismatch (-want +got):\n%s", diff)
	}

	emptyHome := filepath.Join(tmp, "empty")
	emptyBin := filepath.Join(tmp, "empty-bin")
	for _, name := range []string{"mise", "fzf", "atuin", "starship", "zoxide", "carapace"} {
		testkit.WriteExecutable(t, filepath.Join(emptyBin, name), "#!/bin/sh\nexit 0\n", 0o755)
	}
	emptyRes := runFishNoCfg(t, fmt.Sprintf("set -gx PATH %q $PATH; source dot_config/fish/config.fish", emptyBin), fishOpts{
		env:         cleanFishEnv(t, emptyHome, "PLUGIN_TEST_CALLS="+filepath.Join(tmp, "empty-calls"), "ZELLIJ=0"),
		interactive: true,
		timeout:     30 * time.Second,
	})
	if emptyRes.ExitCode != 0 || emptyRes.Stderr != "" {
		t.Fatalf("empty plugins failed: %+v", emptyRes)
	}
}

func TestConfigFishSkipsUnsafeLocalFishFilesWithoutErrors(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	env := cleanFishEnv(t, tmp, "PATH=/usr/bin:/bin", "ZELLIJ=0", "TERM_PROGRAM=ghostty")
	baseCmd := "source dot_config/fish/config.fish"

	for _, pair := range []struct{ file, varName string }{
		{".public.fish", "LOCAL_PUBLIC_OK"},
		{".private.fish", "LOCAL_PRIVATE_OK"},
	} {
		localFish := filepath.Join(tmp, pair.file)
		target := filepath.Join(tmp, pair.file+".target")
		if err := os.WriteFile(target, []byte("set -gx "+pair.varName+" sym\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, localFish); err != nil {
			t.Fatal(err)
		}
		resSym := runFishNoCfg(t, fmt.Sprintf("%s; if set -q %s; echo SYM=1; else; echo SYM=0; end", baseCmd, pair.varName), fishOpts{env: env, interactive: true})
		if resSym.ExitCode != 0 || resSym.Stderr != "" || strings.TrimSpace(resSym.Stdout) != "SYM=0" {
			t.Fatalf("symlink %s leaked: %+v", pair.file, resSym)
		}
		_ = os.Remove(localFish)
		_ = os.Remove(target)

		if err := os.Mkdir(localFish, 0o755); err != nil {
			t.Fatal(err)
		}
		resDir := runFishNoCfg(t, baseCmd, fishOpts{env: env, interactive: true})
		if resDir.ExitCode != 0 || resDir.Stderr != "" {
			t.Fatalf("dir %s failed: %+v", pair.file, resDir)
		}
		_ = os.Remove(localFish)

		if os.Geteuid() != 0 {
			if err := os.WriteFile(localFish, []byte("set -gx "+pair.varName+" unreadable\n"), 0o000); err != nil {
				t.Fatal(err)
			}
			resPerm := runFishNoCfg(t, baseCmd, fishOpts{env: env, interactive: true})
			_ = os.Chmod(localFish, 0o600)
			_ = os.Remove(localFish)
			if resPerm.ExitCode != 0 || resPerm.Stderr != "" {
				t.Fatalf("unreadable %s failed: %+v", pair.file, resPerm)
			}
		}
	}

	pub := filepath.Join(tmp, ".public.fish")
	priv := filepath.Join(tmp, ".private.fish")
	if err := os.WriteFile(pub, []byte("set -gx PUBLIC_OK loaded\nset -gx LOAD_ORDER public\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(priv, []byte("set -gx PRIVATE_OK loaded\nset -gx LOAD_ORDER private\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	resOK := runFishNoCfg(t, baseCmd+`; printf "PUB=%s PRIV=%s ORDER=%s\n" "$PUBLIC_OK" "$PRIVATE_OK" "$LOAD_ORDER"`, fishOpts{env: env, interactive: true})
	if resOK.ExitCode != 0 || resOK.Stderr != "" || strings.TrimSpace(resOK.Stdout) != "PUB=loaded PRIV=loaded ORDER=private" {
		t.Fatalf("valid local fish failed: %+v", resOK)
	}
	resNonInt := runFishNoCfg(t, baseCmd+`; printf "PUB=%s PRIV=%s\n" "$PUBLIC_OK" "$PRIVATE_OK"`, fishOpts{env: env, interactive: false})
	if resNonInt.ExitCode != 0 || resNonInt.Stderr != "" || strings.TrimSpace(resNonInt.Stdout) != "PUB=loaded PRIV=" {
		t.Fatalf("non-interactive fish must load ~/.public.fish only: %+v", resNonInt)
	}
}

func TestThemeFishLoadsFmindColorsWithoutErrors(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	themeDir := filepath.Join(tmp, ".config/fish/themes")
	if err := os.MkdirAll(themeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	themeFile := filepath.Join(themeDir, "fmind.theme")
	content := "# comment\n\nfish_color_operator\nfish_color_command 174ea6\nfish_color_keyword 174ea6 --bold\nfish_color_valid_path --underline\nfish_pager_color_background --background=ffffff\n"
	if err := os.WriteFile(themeFile, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	env := cleanFishEnv(t, tmp, "PATH=/usr/bin:/bin", "ZELLIJ=0", "XDG_CONFIG_HOME="+filepath.Join(tmp, ".config"))
	cmd := "source dot_config/fish/config.fish; set_color $fish_color_command >/dev/null; or exit 1; set_color $fish_color_keyword >/dev/null; or exit 1; printf \"cmd=%s\\nkw=%s\\n\" (string join , -- $fish_color_command[1]) (string join , -- $fish_color_keyword[1..2])"
	res := runFishNoCfg(t, cmd, fishOpts{env: env, interactive: true})
	if res.ExitCode != 0 || res.Stderr != "" {
		t.Fatalf("theme failed: %+v", res)
	}
	if diff := cmp.Diff([]string{"cmd=174ea6", "kw=174ea6,--bold"}, testkit.SplitLines(res.Stdout)); diff != "" {
		t.Fatalf("theme output mismatch (-want +got):\n%s", diff)
	}
	if err := os.Remove(themeFile); err != nil {
		t.Fatal(err)
	}
	missing := runFishNoCfg(t, "source dot_config/fish/config.fish", fishOpts{env: env, interactive: true})
	if missing.ExitCode != 0 || missing.Stderr != "" {
		t.Fatalf("missing theme failed: %+v", missing)
	}
	if os.Geteuid() != 0 {
		if err := os.WriteFile(themeFile, []byte("fish_color_command 174ea6\n"), 0o000); err != nil {
			t.Fatal(err)
		}
		perm := runFishNoCfg(t, "source dot_config/fish/config.fish", fishOpts{env: env, interactive: true})
		_ = os.Chmod(themeFile, 0o600)
		if perm.ExitCode != 0 || perm.Stderr != "" {
			t.Fatalf("unreadable theme failed: %+v", perm)
		}
	}
}

func TestFzfFishSetsThemeFileOnlyWhenPresent(t *testing.T) {
	t.Parallel()
	for _, fetched := range []bool{false, true} {
		name := "absent"
		if fetched {
			name = "present"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			theme := filepath.Join(home, ".config/fzf/theme.conf")
			if fetched {
				if err := os.MkdirAll(filepath.Dir(theme), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(theme, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			env := testkit.EnvWithout(testkit.BaseEnv(t, home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config")), "FZF_DEFAULT_OPTS_FILE")
			res := runFishNoCfg(t, `source dot_config/fish/conf.d/env.fish; set -q FZF_DEFAULT_OPTS_FILE; and echo "file=$FZF_DEFAULT_OPTS_FILE"; echo "cmd=$FZF_CTRL_T_COMMAND"; echo "t=$FZF_CTRL_T_OPTS"; echo "c=$FZF_ALT_C_OPTS"`, fishOpts{env: env, interactive: true})
			if res.ExitCode != 0 || res.Stderr != "" {
				t.Fatalf("fzf.fish failed: %+v", res)
			}
			hasFile := strings.Contains(res.Stdout, "file="+theme)
			if hasFile != fetched {
				t.Fatalf("fetched=%v hasFile=%v stdout=%q", fetched, hasFile, res.Stdout)
			}
			for _, tok := range []string{"cmd=fd --type f --hidden", "--sanitize=always", "--level=3 --git-ignore"} {
				if !strings.Contains(res.Stdout, tok) {
					t.Fatalf("missing %q in %q", tok, res.Stdout)
				}
			}
		})
	}
}

func TestFishEnvExportsShellDefaultsAndTelemetryOptOuts(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	baseMise := testkit.ReadTOMLMap(t, filepath.Join(root, "dot_config/mise/config.toml"))
	baseEnv, _ := baseMise["env"].(map[string]any)
	if _, ok := baseEnv["GOOGLE_WORKSPACE_CLI_KEYRING_BACKEND"]; ok {
		t.Fatal("GOOGLE_WORKSPACE_CLI_KEYRING_BACKEND must live only in macos.toml")
	}
	if _, ok := baseEnv["EZA_CONFIG_DIR"]; ok {
		t.Fatal("EZA_CONFIG_DIR must live only in macos.toml")
	}
	macMise := testkit.ReadTOMLMap(t, filepath.Join(root, "dot_config/mise/conf.d/macos.toml"))
	macEnv, _ := macMise["env"].(map[string]any)
	if len(macEnv) != 2 || macEnv["EZA_CONFIG_DIR"] != "{{env.HOME}}/.config/eza" || macEnv["GOOGLE_WORKSPACE_CLI_KEYRING_BACKEND"] != "file" {
		t.Fatalf("unexpected macos env: %v", macEnv)
	}
	ignoreBytes, err := os.ReadFile(filepath.Join(root, ".chezmoiignore"))
	if err != nil {
		t.Fatal(err)
	}
	linuxIgn := testkit.RunChezmoi(t, root, "", string(ignoreBytes), testkit.BaseEnv(t, t.TempDir()), "execute-template", "--override-data", `{"chezmoi":{"os":"linux"}}`)
	darwinIgn := testkit.RunChezmoi(t, root, "", string(ignoreBytes), testkit.BaseEnv(t, t.TempDir()), "execute-template", "--override-data", `{"chezmoi":{"os":"darwin"}}`)
	if !slices.Contains(testkit.SplitLines(linuxIgn), ".config/mise/conf.d/macos.toml") {
		t.Fatal("linux must ignore macos.toml")
	}
	if slices.Contains(testkit.SplitLines(darwinIgn), ".config/mise/conf.d/macos.toml") {
		t.Fatal("darwin must not ignore macos.toml")
	}

	tmp := t.TempDir()
	envFile := filepath.Join(root, "dot_config/fish/conf.d/env.fish")
	base := []string{"HOME=" + tmp, "PATH=/usr/bin:/bin"}
	parseNull := func(s string) map[string]string {
		m := make(map[string]string)
		for entry := range strings.SplitSeq(s, "\x00") {
			k, v, ok := strings.Cut(entry, "=")
			if ok {
				m[k] = v
			}
		}
		return m
	}
	dumpEnv := `for k in (set -xn); printf '%s=%s\0' $k (string join : -- $$k); end`
	beforeRes := runFishNoCfg(t, dumpEnv, fishOpts{env: base, timeout: 10 * time.Second})
	if beforeRes.ExitCode != 0 {
		t.Fatalf("fish env dump before failed (%d): %s", beforeRes.ExitCode, beforeRes.Stderr)
	}
	afterRes := runFishNoCfg(t, fmt.Sprintf("source %s; %s", testkit.ShellSingleQuote(envFile), dumpEnv), fishOpts{env: base, timeout: 10 * time.Second})
	if afterRes.ExitCode != 0 {
		t.Fatalf("fish env dump after failed (%d): %s", afterRes.ExitCode, afterRes.Stderr)
	}
	before := parseNull(beforeRes.Stdout)
	after := parseNull(afterRes.Stdout)
	exported := make(map[string]string)
	for k, v := range after {
		if before[k] != v {
			exported[k] = v
		}
	}
	for k, want := range map[string]string{
		"AGENTS_CLI_TELEMETRY":                "0",
		"AWS_CLI_AGENT_TOOLKIT_HINT_DISABLED": "true",
		"CF_SEND_TELEMETRY":                   "0",
		"DO_NOT_TRACK":                        "1",
		"EDITOR":                              filepath.Join(tmp, ".local/bin/nvim-tty"),
		"PAGER":                               "bat",
		"XDG_CONFIG_HOME":                     filepath.Join(tmp, ".config"),
	} {
		if exported[k] != want {
			t.Fatalf("exported[%s] = %q, want %q", k, exported[k], want)
		}
	}
}

func TestFishEnvRepairsBrokenShellAndPreservesValidLoginShell(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	envFile := filepath.Join(testkit.RepoRoot(t), "dot_config/fish/conf.d/env.fish")
	repaired := runFishNoCfg(t, fmt.Sprintf("source %s; printf '%%s' $SHELL", testkit.ShellSingleQuote(envFile)), fishOpts{
		env:     []string{"HOME=" + tmp, "PATH=/usr/bin:/bin", "SHELL=" + filepath.Join(tmp, "missing-fish")},
		timeout: 10 * time.Second,
	})
	info, err := os.Stat(repaired.Stdout)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
		t.Fatalf("repaired SHELL %q not executable: %v", repaired.Stdout, err)
	}
	preserved := runFishNoCfg(t, fmt.Sprintf("source %s; printf '%%s' $SHELL", testkit.ShellSingleQuote(envFile)), fishOpts{
		env:     []string{"HOME=" + tmp, "PATH=/usr/bin:/bin", "SHELL=/bin/sh"},
		timeout: 10 * time.Second,
	})
	if preserved.Stdout != "/bin/sh" {
		t.Fatalf("preserved SHELL = %q, want /bin/sh", preserved.Stdout)
	}
}

func TestFishLoginFunctionsRejectEnvOverridesAndValidateFlags(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	fnDir := filepath.Join(root, "dot_config/fish/functions")
	tmp := t.TempDir()

	for _, tc := range []struct {
		name    string
		cmd     string
		env     []string
		wantErr string
	}{
		{
			name:    "github-env-token",
			cmd:     "login-github --check",
			env:     []string{"HOME=" + tmp, "PATH=/usr/bin:/bin", "GH_TOKEN=dummy"},
			wantErr: "GH_TOKEN",
		},
		{
			name:    "github-unknown-flag",
			cmd:     "login-github --nope",
			env:     []string{"HOME=" + tmp, "PATH=/usr/bin:/bin"},
			wantErr: "unknown option",
		},
		{
			name:    "gcp-env-credentials",
			cmd:     "login-gcp --check",
			env:     []string{"HOME=" + tmp, "PATH=/usr/bin:/bin", "GOOGLE_APPLICATION_CREDENTIALS=/tmp/sa.json"},
			wantErr: "GOOGLE_APPLICATION_CREDENTIALS",
		},
		{
			name:    "gcp-unknown-flag",
			cmd:     "login-gcp --nope",
			env:     []string{"HOME=" + tmp, "PATH=/usr/bin:/bin"},
			wantErr: "unknown option",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			script := fmt.Sprintf("set -p fish_function_path %q; %s", fnDir, tc.cmd)
			res := runFishNoCfg(t, script, fishOpts{env: tc.env, timeout: 10 * time.Second})
			if res.ExitCode == 0 || !strings.Contains(res.Stderr, tc.wantErr) {
				t.Fatalf("%s: exit=%d stderr=%q want substring %q", tc.name, res.ExitCode, res.Stderr, tc.wantErr)
			}
		})
	}
}

func TestFishLoginGitHubBehavioralContracts(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	fnDir := filepath.Join(root, "dot_config/fish/functions")
	jqBin := testkit.RequireNativeBinary(t, "jq")
	allScopes := "gist, notifications, project, read:audit_log, read:discussion, read:enterprise, read:gpg_key, read:org, read:packages, read:public_key, read:ssh_signing_key, read:user, repo, user:email, workflow"

	runCase := func(t *testing.T, statusJSON, cmd string) (testkit.Result, []string) {
		t.Helper()
		tmp := t.TempDir()
		binDir := filepath.Join(tmp, "bin")
		logFile := filepath.Join(tmp, "gh.log")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(jqBin, filepath.Join(binDir, "jq")); err != nil {
			t.Fatal(err)
		}
		ghStub := `#!/bin/sh
if [ "$1" = "auth" ] && [ "$2" = "status" ]; then
  printf '%s\n' "$FAKE_GH_STATUS"
  exit 0
fi
printf '%s\n' "$*" >> "$FAKE_GH_LOG"
exit 0
`
		testkit.WriteExecutable(t, filepath.Join(binDir, "gh"), ghStub, 0o755)
		env := []string{
			"HOME=" + tmp,
			"PATH=" + binDir + ":/usr/bin:/bin",
			"FAKE_GH_STATUS=" + statusJSON,
			"FAKE_GH_LOG=" + logFile,
		}
		script := fmt.Sprintf("set -p fish_function_path %q; %s", fnDir, cmd)
		res := runFishNoCfg(t, script, fishOpts{env: env, timeout: 10 * time.Second})
		var calls []string
		if data, err := os.ReadFile(logFile); err == nil {
			calls = testkit.SplitLines(string(data))
		}
		return res, calls
	}

	t.Run("ready-check-passes", func(t *testing.T) {
		t.Parallel()
		status := fmt.Sprintf(`{"hosts":{"github.com":[{"login":"alice","active":true,"state":"success","scopes":%q}]}}`, allScopes)
		res, calls := runCase(t, status, "login-github --check")
		if res.ExitCode != 0 || !strings.Contains(res.Stdout, "github: ready (alice)") || len(calls) != 0 {
			t.Fatalf("ready check = (%+v, calls=%v)", res, calls)
		}
	})

	t.Run("expired-token-fails-check", func(t *testing.T) {
		t.Parallel()
		status := fmt.Sprintf(`{"hosts":{"github.com":[{"login":"alice","active":true,"state":"error","scopes":%q}]}}`, allScopes)
		res, _ := runCase(t, status, "login-github --check")
		if res.ExitCode != 1 {
			t.Fatalf("expired token exit=%d, want 1 (stdout=%q stderr=%q)", res.ExitCode, res.Stdout, res.Stderr)
		}
	})

	t.Run("forbidden-scope-fails-check", func(t *testing.T) {
		t.Parallel()
		status := fmt.Sprintf(`{"hosts":{"github.com":[{"login":"alice","active":true,"state":"success","scopes":%q}]}}`, allScopes+", admin:enterprise")
		res, _ := runCase(t, status, "login-github --check")
		if res.ExitCode != 1 {
			t.Fatalf("forbidden scope exit=%d, want 1", res.ExitCode)
		}
	})

	t.Run("fresh-login-runs-single-oauth-flow", func(t *testing.T) {
		t.Parallel()
		res, calls := runCase(t, `{"hosts":{"github.com":[]}}`, "login-github")
		if res.ExitCode != 0 || len(calls) != 1 || !strings.HasPrefix(calls[0], "auth login ") {
			t.Fatalf("fresh login = (exit=%d stderr=%q calls=%v), want single auth login", res.ExitCode, res.Stderr, calls)
		}
	})

	t.Run("missing-scope-runs-single-refresh", func(t *testing.T) {
		t.Parallel()
		status := `{"hosts":{"github.com":[{"login":"alice","active":true,"state":"success","scopes":"repo"}]}}`
		res, calls := runCase(t, status, "login-github")
		if res.ExitCode != 0 || len(calls) != 1 || !strings.HasPrefix(calls[0], "auth refresh ") {
			t.Fatalf("scope repair = (exit=%d stderr=%q calls=%v), want single auth refresh", res.ExitCode, res.Stderr, calls)
		}
	})
}

func TestFishLoginGCPBehavioralContracts(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	fnDir := filepath.Join(root, "dot_config/fish/functions")
	jqBin := testkit.RequireNativeBinary(t, "jq")

	runCase := func(t *testing.T, acct, adcContent string, cliOK, adcTokenOK bool) testkit.Result {
		t.Helper()
		tmp := t.TempDir()
		binDir := filepath.Join(tmp, "bin")
		gcloudDir := filepath.Join(tmp, ".config/gcloud")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(gcloudDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(jqBin, filepath.Join(binDir, "jq")); err != nil {
			t.Fatal(err)
		}
		if adcContent != "" {
			if err := os.WriteFile(filepath.Join(gcloudDir, "application_default_credentials.json"), []byte(adcContent), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		cliExit, adcExit := "1", "1"
		if cliOK {
			cliExit = "0"
		}
		if adcTokenOK {
			adcExit = "0"
		}
		gcloudStub := `#!/bin/sh
case "$*" in
  "config get-value core/account --quiet") printf '%s\n' "$FAKE_ACCT"; exit 0 ;;
  "auth print-access-token --quiet") exit "$FAKE_CLI_EXIT" ;;
  "auth application-default print-access-token --quiet") exit "$FAKE_ADC_EXIT" ;;
esac
exit 1
`
		testkit.WriteExecutable(t, filepath.Join(binDir, "gcloud"), gcloudStub, 0o755)
		env := []string{
			"HOME=" + tmp,
			"PATH=" + binDir + ":/usr/bin:/bin",
			"FAKE_ACCT=" + acct,
			"FAKE_CLI_EXIT=" + cliExit,
			"FAKE_ADC_EXIT=" + adcExit,
		}
		script := fmt.Sprintf("set -p fish_function_path %q; login-gcp --check", fnDir)
		return runFishNoCfg(t, script, fishOpts{env: env, timeout: 10 * time.Second})
	}

	if res := runCase(t, "alice@example.com", `{"type":"authorized_user"}`, true, true); res.ExitCode != 0 || !strings.Contains(res.Stdout, "gcp: ready") {
		t.Fatalf("ready gcp check failed: %+v", res)
	}
	if res := runCase(t, "alice@example.com", `{corrupted-json`, true, true); res.ExitCode != 1 {
		t.Fatalf("corrupted ADC JSON should fail check, got %+v", res)
	}
	if res := runCase(t, "bot@"+"example.gserviceaccount.com", `{"type":"authorized_user"}`, true, true); res.ExitCode != 1 {
		t.Fatalf("service account should fail check, got %+v", res)
	}
	if res := runCase(t, "alice@example.com", "", true, true); res.ExitCode != 1 {
		t.Fatalf("missing ADC file should fail check, got %+v", res)
	}
}
