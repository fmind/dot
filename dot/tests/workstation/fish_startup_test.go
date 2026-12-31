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

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestFishAliasesLoadWithoutErrors(t *testing.T) {
	t.Parallel()
	res := runFishNoCfg(t, "source dot_config/fish/conf.d/aliases.fish; or exit 1; functions -q login-github login-gcp; or exit 1; abbr --list", fishOpts{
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

func TestFishEnvRefreshesThemePathsInNonInteractiveShells(t *testing.T) {
	t.Parallel()
	envFile := filepath.Join(testkit.RepoRoot(t), "dot_config/fish/conf.d/env.fish")
	script := fmt.Sprintf(
		`source %s; printf "FZF=%%s\nGLAMOUR=%%s\nLG=%%s\n" "$FZF_DEFAULT_OPTS_FILE" "$GLAMOUR_STYLE" "$LG_CONFIG_FILE"`,
		testkit.ShellSingleQuote(envFile),
	)

	tmp := t.TempDir()
	for _, rel := range []string{
		".agents/themes/fzf/fmind.conf",
		".agents/themes/glamour/fmind.json",
		".agents/themes/lazygit/fmind.yml",
	} {
		p := filepath.Join(tmp, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("ok\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	refreshed := runFishNoCfg(t, script, fishOpts{
		env: []string{
			"HOME=" + tmp,
			"PATH=/usr/bin:/bin",
			"FZF_DEFAULT_OPTS_FILE=/stale/fzf/theme.conf",
			"GLAMOUR_STYLE=/stale/glamour/fmind.json",
			"LG_CONFIG_FILE=/stale/lazygit/config.yml,/stale/lazygit/theme.yml",
		},
		timeout: 10 * time.Second,
	})
	if refreshed.ExitCode != 0 || refreshed.Stderr != "" {
		t.Fatalf("non-interactive env.fish failed: %+v", refreshed)
	}
	want := strings.Join([]string{
		"FZF=" + filepath.Join(tmp, ".agents/themes/fzf/fmind.conf"),
		"GLAMOUR=" + filepath.Join(tmp, ".agents/themes/glamour/fmind.json"),
		"LG=" + filepath.Join(tmp, ".config/lazygit/config.yml") + "," + filepath.Join(tmp, ".agents/themes/lazygit/fmind.yml"),
	}, "\n")
	if strings.TrimSpace(refreshed.Stdout) != want {
		t.Fatalf("theme env = %q, want %q", strings.TrimSpace(refreshed.Stdout), want)
	}

	emptyHome := t.TempDir()
	absent := runFishNoCfg(t, script, fishOpts{
		env:     []string{"HOME=" + emptyHome, "PATH=/usr/bin:/bin"},
		timeout: 10 * time.Second,
	})
	if absent.ExitCode != 0 || absent.Stderr != "" || strings.TrimSpace(absent.Stdout) != "FZF=\nGLAMOUR=\nLG=" {
		t.Fatalf("missing themes should leave vars empty: %+v", absent)
	}
}
