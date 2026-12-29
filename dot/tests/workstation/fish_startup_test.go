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
	if res.Stderr != "" || res.ExitCode != 0 || len(splitLines(res.Stdout)) == 0 {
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
		paths := splitLines(res.Stdout)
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
				paths := splitLines(res.Stdout)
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
	for _, name := range []string{"mise", "fzf", "atuin", "starship", "zoxide"} {
		script := fmt.Sprintf("#!/bin/sh\nprintf \"%%s %%s\\n\" %q \"$*\" >> \"$PLUGIN_TEST_CALLS\"\nprintf \"set -g stub_%s live\\n\"\n", name, name)
		testkit.WriteExecutable(t, filepath.Join(binDir, name), script, 0o755)
	}
	env := cleanFishEnv(t, tmp, "PLUGIN_TEST_CALLS="+calls, "ZELLIJ=0")
	cmd := fmt.Sprintf("set -gx PATH %q $PATH; source dot_config/fish/config.fish; printf \"mise=%%s atuin=%%s fzf=%%s starship=%%s zoxide=%%s\\n\" \"$stub_mise\" \"$stub_atuin\" \"$stub_fzf\" \"$stub_starship\" \"$stub_zoxide\"", binDir)
	res := runFishNoCfg(t, cmd, fishOpts{env: env, interactive: true, timeout: 30 * time.Second})
	if res.ExitCode != 0 || res.Stderr != "" {
		t.Fatalf("plugins init failed: %+v", res)
	}
	if strings.TrimSpace(res.Stdout) != "mise=live atuin=live fzf=live starship=live zoxide=live" {
		t.Fatalf("stdout = %q", res.Stdout)
	}
	wantCalls := []string{
		"mise activate fish",
		"fzf --fish",
		"atuin init fish",
		"starship init fish --print-full-init",
		"zoxide init fish",
	}
	if diff := cmp.Diff(wantCalls, readFileLines(t, calls)); diff != "" {
		t.Fatalf("calls mismatch (-want +got):\n%s", diff)
	}

	emptyHome := filepath.Join(tmp, "empty")
	emptyBin := filepath.Join(tmp, "empty-bin")
	for _, name := range []string{"mise", "fzf", "atuin", "starship", "zoxide"} {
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
	if diff := cmp.Diff([]string{"cmd=174ea6", "kw=174ea6,--bold"}, splitLines(res.Stdout)); diff != "" {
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
	baseMise := readTOMLMap(t, filepath.Join(root, "dot_config/mise/config.toml"))
	baseEnv, _ := baseMise["env"].(map[string]any)
	if _, ok := baseEnv["GOOGLE_WORKSPACE_CLI_KEYRING_BACKEND"]; ok {
		t.Fatal("GOOGLE_WORKSPACE_CLI_KEYRING_BACKEND must live only in macos.toml")
	}
	if _, ok := baseEnv["EZA_CONFIG_DIR"]; ok {
		t.Fatal("EZA_CONFIG_DIR must live only in macos.toml")
	}
	macMise := readTOMLMap(t, filepath.Join(root, "dot_config/mise/conf.d/macos.toml"))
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
	if !slices.Contains(splitLines(linuxIgn), ".config/mise/conf.d/macos.toml") {
		t.Fatal("linux must ignore macos.toml")
	}
	if slices.Contains(splitLines(darwinIgn), ".config/mise/conf.d/macos.toml") {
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
	before := parseNull(runFishNoCfg(t, "env -0", fishOpts{env: base, timeout: 10 * time.Second}).Stdout)
	after := parseNull(runFishNoCfg(t, fmt.Sprintf("source %s; env -0", shellSingleQuote(envFile)), fishOpts{env: base, timeout: 10 * time.Second}).Stdout)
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
	repaired := runFishNoCfg(t, fmt.Sprintf("source %s; printf '%%s' $SHELL", shellSingleQuote(envFile)), fishOpts{
		env:     []string{"HOME=" + tmp, "PATH=/usr/bin:/bin", "SHELL=" + filepath.Join(tmp, "missing-fish")},
		timeout: 10 * time.Second,
	})
	info, err := os.Stat(repaired.Stdout)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
		t.Fatalf("repaired SHELL %q not executable: %v", repaired.Stdout, err)
	}
	preserved := runFishNoCfg(t, fmt.Sprintf("source %s; printf '%%s' $SHELL", shellSingleQuote(envFile)), fishOpts{
		env:     []string{"HOME=" + tmp, "PATH=/usr/bin:/bin", "SHELL=/bin/sh"},
		timeout: 10 * time.Second,
	})
	if preserved.Stdout != "/bin/sh" {
		t.Fatalf("preserved SHELL = %q, want /bin/sh", preserved.Stdout)
	}
}

func TestDotFishLauncherLayoutsAndFallback(t *testing.T) {
	t.Parallel()
	launcher := filepath.Join(testkit.RepoRoot(t), "dot_local/bin/executable_dot-fish")
	for _, tc := range []struct {
		name string
		rel  string
	}{
		{"linux_binary", "installs/fish/latest/fish"},
		{"macos_usr_local", "installs/fish/latest/usr/local/bin/fish"},
		{"shim_fallback", "shims/fish"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			dataDir := filepath.Join(tmp, "mise")
			target := filepath.Join(dataDir, filepath.FromSlash(tc.rel))
			testkit.WriteExecutable(t, target, "#!/bin/sh\nprintf '%s:%s\\n' "+tc.name+" \"$*\"\n", 0o755)
			res := testkit.Run(t, testkit.RunOpts{
				Env:     []string{"HOME=" + tmp, "MISE_DATA_DIR=" + dataDir, "PATH=/usr/bin:/bin"},
				Timeout: 10 * time.Second,
			}, launcher, "-c", "true")
			if res.ExitCode != 0 || strings.TrimSpace(res.Stdout) != tc.name+":-c true" {
				t.Fatalf("%s launcher = %+v", tc.name, res)
			}
		})
	}
}
