package workstation_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/testkit"
)

type harnessEnv struct {
	home   string
	source string
	config string
}

func newHarnessEnv(tb testing.TB) *harnessEnv {
	tb.Helper()
	home := tb.TempDir()
	source := filepath.Join(home, "source")
	if err := os.MkdirAll(source, 0o755); err != nil {
		tb.Fatal(err)
	}
	cfg := filepath.Join(home, "chezmoi.toml")
	if err := os.WriteFile(cfg, nil, 0o600); err != nil {
		tb.Fatal(err)
	}
	return &harnessEnv{home: home, source: source, config: cfg}
}

func (h *harnessEnv) render(tb testing.TB, tmplRel string) string {
	tb.Helper()
	data, err := os.ReadFile(filepath.Join(testkit.RepoRoot(tb), tmplRel))
	if err != nil {
		tb.Fatal(err)
	}
	tmplPath := filepath.Join(h.home, "input.tmpl")
	if err := os.WriteFile(tmplPath, data, 0o600); err != nil {
		tb.Fatal(err)
	}
	env := testkit.BaseEnv(tb, h.home)
	return testkit.RunChezmoi(tb, h.source, h.config, "", env, "execute-template", "--file", tmplPath)
}

func TestGitIdentityAndPersonalOverridePrecedence(t *testing.T) {
	t.Parallel()
	h := newHarnessEnv(t)
	name := `Ada "Lovelace" # tools \ engineering`
	nameJSON, err := json.Marshal(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.config, []byte("[data]\ngit_name = "+string(nameJSON)+"\ngit_email = \"ada@example.com\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rendered := filepath.Join(h.home, "gitconfig")
	if err := os.WriteFile(rendered, []byte(h.render(t, "dot_gitconfig.tmpl")), 0o600); err != nil {
		t.Fatal(err)
	}
	git := testkit.RequireNativeBinary(t, "git")
	for key, want := range map[string]string{"user.name": name, "user.email": "ada@example.com"} {
		res := testkit.Run(t, testkit.RunOpts{Timeout: 10 * time.Second}, git, "config", "--file", rendered, "--get", key)
		if res.ExitCode != 0 || strings.TrimSuffix(res.Stdout, "\n") != want {
			t.Fatalf("git config %s = %q (exit %d), want %q", key, res.Stdout, res.ExitCode, want)
		}
	}

	if err := os.WriteFile(h.config, []byte("[data]\ngit_email = \"ada@work.example\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	defaultPersonal := h.render(t, "dot_config/git/personal.gitconfig.tmpl")
	if !strings.Contains(defaultPersonal, `email = "github@fmind.dev"`) || strings.Contains(defaultPersonal, "name =") || !strings.Contains(defaultPersonal, "gpgSign = false") {
		t.Fatalf("unexpected default personal gitconfig:\n%s", defaultPersonal)
	}
	if err := os.WriteFile(h.config, []byte("[data]\ngit_email = \"ada@work.example\"\ngit_personal_name = \"Ada (Personal)\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := h.render(t, "dot_config/git/personal.gitconfig.tmpl"); !strings.Contains(got, `name = "Ada (Personal)"`) {
		t.Fatalf("expected personal name override:\n%s", got)
	}

	if err := os.WriteFile(h.config, []byte("[data]\ngit_name = \"Ada\"\ngit_email = \"ada@work.example\"\ngit_personal_email = \"ada@personal.example\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(h.home, ".config/git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(h.home, ".ssh"), 0o755); err != nil {
		t.Fatal(err)
	}
	signingKey := filepath.Join(h.home, ".ssh/id_ed25519_signing")
	if err := os.WriteFile(signingKey, []byte("fixture\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.home, ".config/git/personal.gitconfig"), []byte(h.render(t, "dot_config/git/personal.gitconfig.tmpl")), 0o600); err != nil {
		t.Fatal(err)
	}
	corpKey := filepath.Join(h.home, "corp_key")
	corpSigners := filepath.Join(h.home, "corp_signers")
	localCfg := "[user]\n\temail = \"ada@local-work.example\"\n\tname = \"Ada (Corp)\"\n\tsigningKey = \"" + corpKey + "\"\n[gpg]\n\tformat = openpgp\n[gpg \"ssh\"]\n\tallowedSignersFile = \"" + corpSigners + "\"\n"
	if err := os.WriteFile(filepath.Join(h.home, ".config/git/config.local"), []byte(localCfg), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rendered, []byte(h.render(t, "dot_gitconfig.tmpl")), 0o600); err != nil {
		t.Fatal(err)
	}
	env := testkit.BaseEnv(t, h.home, "GIT_CONFIG_GLOBAL="+rendered, "GIT_CONFIG_NOSYSTEM=1")
	personalSigners := filepath.Join(h.home, ".config/git/allowed_signers")
	for _, tc := range []struct {
		dir, email, name, key, signers string
	}{
		{"fmind/project", "ada@personal.example", "Ada", signingKey, personalSigners},
		{"source", "ada@personal.example", "Ada", signingKey, personalSigners},
		{"work/project", "ada@local-work.example", "Ada (Corp)", corpKey, corpSigners},
	} {
		repo := filepath.Join(h.home, tc.dir)
		if err := os.MkdirAll(repo, 0o755); err != nil {
			t.Fatal(err)
		}
		if res := testkit.Run(t, testkit.RunOpts{Env: env}, git, "init", "-q", repo); res.ExitCode != 0 {
			t.Fatalf("git init %s failed: %s", repo, res.Stderr)
		}
		for _, kv := range []struct {
			k, want string
			isPath  bool
		}{
			{"user.email", tc.email, false},
			{"user.name", tc.name, false},
			{"user.signingkey", tc.key, true},
			{"gpg.ssh.allowedSignersFile", tc.signers, true},
		} {
			args := []string{"-C", repo, "config"}
			if kv.isPath {
				args = append(args, "--type=path")
			}
			args = append(args, kv.k)
			res := testkit.Run(t, testkit.RunOpts{Env: env}, git, args...)
			if res.ExitCode != 0 || strings.TrimSpace(res.Stdout) != kv.want {
				t.Fatalf("%s %s = %q (exit %d), want %q", tc.dir, kv.k, strings.TrimSpace(res.Stdout), res.ExitCode, kv.want)
			}
		}
	}

	personalKey := filepath.Join(h.home, ".ssh/id_ed25519_signing_fmind")
	if err := os.WriteFile(h.config, []byte("[data]\ngit_name = \"Ada\"\ngit_email = \"ada@work.example\"\ngit_personal_email = \"ada@personal.example\"\ngit_personal_signing_key = \"~/.ssh/id_ed25519_signing_fmind\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := h.render(t, "dot_config/git/personal.gitconfig.tmpl"); !strings.Contains(got, "gpgSign = false") {
		t.Fatalf("expected gpgSign = false when personal key missing:\n%s", got)
	}
	if err := os.WriteFile(personalKey, []byte("personal-fixture\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.home, ".config/git/personal.gitconfig"), []byte(h.render(t, "dot_config/git/personal.gitconfig.tmpl")), 0o600); err != nil {
		t.Fatal(err)
	}
	res := testkit.Run(t, testkit.RunOpts{Env: env}, git, "-C", filepath.Join(h.home, "fmind/project"), "config", "--type=path", "user.signingkey")
	if res.ExitCode != 0 || strings.TrimSpace(res.Stdout) != personalKey {
		t.Fatalf("personal signingkey = %q, want %q", strings.TrimSpace(res.Stdout), personalKey)
	}
	res = testkit.Run(t, testkit.RunOpts{Env: env}, git, "-C", filepath.Join(h.home, "work/project"), "config", "--type=path", "user.signingkey")
	if res.ExitCode != 0 || strings.TrimSpace(res.Stdout) != corpKey {
		t.Fatalf("work signingkey = %q, want %q", strings.TrimSpace(res.Stdout), corpKey)
	}
}

func TestGitConfigDefaultsAndTooling(t *testing.T) {
	t.Parallel()
	h := newHarnessEnv(t)
	if err := os.WriteFile(h.config, []byte("[data]\ngit_name = \"Ada\"\ngit_email = \"ada@example.com\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rendered := filepath.Join(h.home, "gitconfig")
	if err := os.WriteFile(rendered, []byte(h.render(t, "dot_gitconfig.tmpl")), 0o600); err != nil {
		t.Fatal(err)
	}
	git := testkit.RequireNativeBinary(t, "git")
	opts := testkit.RunOpts{Timeout: 10 * time.Second}

	for key, want := range map[string]string{
		"alias.dt":             "difftool",
		"core.editor":          "nvim-tty",
		"core.pager":           "delta-tty",
		"delta.side-by-side":   "hunk,120",
		"delta.wrap-max-lines": "4",
		"diff.tool":            "nvimdiff",
		"fetch.pruneTags":      "true",
	} {
		res := testkit.Run(t, opts, git, "config", "--file", rendered, "--get", key)
		if res.ExitCode != 0 || strings.TrimSuffix(res.Stdout, "\n") != want {
			t.Fatalf("git config %s = %q (exit %d), want %q", key, res.Stdout, res.ExitCode, want)
		}
	}

	if res := testkit.Run(t, opts, git, "config", "--file", rendered, "--get", "difftool.nvim.cmd"); res.ExitCode != 1 {
		t.Fatalf("difftool.nvim.cmd = %q (exit %d), want unset (exit 1)", res.Stdout, res.ExitCode)
	}

	ghCred := testkit.Run(t, opts, git, "config", "--file", rendered, "--get-all", "credential.https://github.com.helper")
	gotHelpers := strings.Split(strings.TrimSuffix(ghCred.Stdout, "\n"), "\n")
	wantHelpers := []string{"", "!gh auth git-credential"}
	if ghCred.ExitCode != 0 || cmp.Diff(wantHelpers, gotHelpers) != "" {
		t.Fatalf("credential.https://github.com.helper exit=%d diff (-want +got):\n%s", ghCred.ExitCode, cmp.Diff(wantHelpers, gotHelpers))
	}

	if res := testkit.Run(t, opts, git, "config", "--file", rendered, "--get-all", "credential.https://gist.github.com.helper"); res.ExitCode != 1 {
		t.Fatalf("credential.https://gist.github.com.helper = %q (exit %d), want unset (exit 1)", res.Stdout, res.ExitCode)
	}
}

func TestChezmoiTOMLPreservesHostLocalDataOverrides(t *testing.T) {
	t.Parallel()
	h := newHarnessEnv(t)
	copyFile(t, filepath.Join(testkit.RepoRoot(t), ".chezmoi.toml.tmpl"), filepath.Join(h.source, ".chezmoi.toml.tmpl"))
	if err := os.WriteFile(h.config, []byte("[data]\ngit_name = \"Ada\"\ngit_email = \"ada@work.example\"\ngit_personal_email = \"ada@personal.example\"\ngit_personal_name = \"Ada (Personal)\"\ngit_personal_signing_key = \"~/.ssh/id_ed25519_signing_fmind\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := []string{"HOME=" + h.home, "PATH=" + os.Getenv("PATH")}
	testkit.RunChezmoi(t, h.source, h.config, "", env, "init", "--promptDefaults", "--config-path", h.config, "--persistent-state", filepath.Join(h.home, "state.boltdb"))
	parsed := readTOMLMap(t, h.config)
	data, _ := parsed["data"].(map[string]any)
	if data["git_personal_name"] != "Ada (Personal)" || data["git_personal_signing_key"] != "~/.ssh/id_ed25519_signing_fmind" {
		t.Fatalf("unexpected data map: %v", data)
	}
}

func TestDotHooksPassSourcePathLiterallyDuringApply(t *testing.T) {
	t.Parallel()
	h := newHarnessEnv(t)
	testkit.WriteExecutable(t, filepath.Join(h.home, ".local/bin/dot"), "#!/bin/sh\nprintf '%s\\n' \"$@\" >>\"$CALL_LOG\"\n", 0o755)
	log := filepath.Join(h.home, "calls")
	for _, name := range []string{"source with spaces", "source 'quoted' $(printf changed)", "source `printf changed` $UNSET "} {
		source := filepath.Join(h.home, name)
		if err := os.MkdirAll(source, 0o755); err != nil {
			t.Fatal(err)
		}
		copyFile(t, filepath.Join(testkit.RepoRoot(t), "run_after_dot-sync.sh"), filepath.Join(source, "run_after_dot-sync.sh"))
		if err := os.Chmod(filepath.Join(source, "run_after_dot-sync.sh"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(log, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		testkit.RunChezmoi(t, source, h.config, "", []string{"HOME=" + h.home, "PATH=/usr/bin:/bin", "CALL_LOG=" + log}, "apply", "--force")
		data, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		want := []string{"sync", "--source", source, "--quiet", "trust", "all", source}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Fatalf("%q mismatch (-want +got):\n%s", name, diff)
		}
	}
}

func TestZellijConfigValidatesNatively(t *testing.T) {
	t.Parallel()
	zellij, ok := testkit.NativeBinary("zellij")
	if !ok {
		if os.Getenv("CI") != "" {
			t.Fatal("Zellij must be installed in CI via mise.toml")
		}
		t.Skip("Zellij native validation requires the workstation tool")
	}
	res := testkit.Run(t, testkit.RunOpts{Timeout: 10 * time.Second}, zellij, "-c", filepath.Join(testkit.RepoRoot(t), "dot_config/zellij/config.kdl"), "setup", "--check")
	if res.ExitCode != 0 || !strings.Contains(res.Stdout, "[CONFIG FILE]: Well defined.") {
		t.Fatalf("zellij check failed (%d):\nstdout=%s\nstderr=%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}

func TestAgentPTYPagerAndSearchHygiene(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	h := newHarnessEnv(t)
	batBytes, err := os.ReadFile(filepath.Join(root, "dot_config/bat/agent.conf"))
	if err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{`--color="never"`, `--paging="never"`, `--style="plain"`} {
		if !strings.Contains(string(batBytes), flag) {
			t.Fatalf("bat/agent.conf missing %s", flag)
		}
	}
	fdIgnoreBytes, err := os.ReadFile(filepath.Join(root, "dot_config/fd/ignore"))
	if err != nil {
		t.Fatal(err)
	}
	for _, pat := range []string{"*.map", "*.min.css", "*.min.js", "*.lock", "lazy-lock.json"} {
		if !strings.Contains(string(fdIgnoreBytes), pat) {
			t.Fatalf("fd/ignore missing %s", pat)
		}
	}
	rgRendered := h.render(t, "dot_config/ripgrep/config.tmpl")
	for _, line := range []string{
		"--ignore-file=" + filepath.Join(h.home, ".config/fd/ignore"),
		"--max-columns=500",
		"--max-columns-preview",
	} {
		if !strings.Contains(rgRendered, line) {
			t.Fatalf("ripgrep config missing %s", line)
		}
	}
	if strings.Contains(rgRendered, "--glob=!*.lock") || strings.Contains(rgRendered, "--glob=!mise.lock") {
		t.Fatalf("ripgrep config must delegate lockfile skips to fd/ignore:\n%s", rgRendered)
	}
	if rgBin, ok := testkit.NativeBinary("rg"); ok {
		if err := os.MkdirAll(filepath.Join(h.home, ".config/fd"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(h.home, ".config/fd/ignore"), fdIgnoreBytes, 0o600); err != nil {
			t.Fatal(err)
		}
		rgCfg := filepath.Join(h.home, "ripgreprc")
		if err := os.WriteFile(rgCfg, []byte(rgRendered), 0o600); err != nil {
			t.Fatal(err)
		}
		scanDir := filepath.Join(h.home, "scan")
		if err := os.MkdirAll(scanDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(scanDir, "mise.lock"), []byte("needle_lock_token\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		env := testkit.BaseEnv(t, h.home, "RIPGREP_CONFIG_PATH="+rgCfg)
		defaultRes := testkit.Run(t, testkit.RunOpts{Dir: scanDir, Env: env}, rgBin, "needle_lock_token", ".")
		if defaultRes.ExitCode == 0 {
			t.Fatalf("expected rg with config to skip mise.lock by default, got: %s", defaultRes.Stdout)
		}
		unrestrictedRes := testkit.Run(t, testkit.RunOpts{Dir: scanDir, Env: env}, rgBin, "--no-ignore-files", "needle_lock_token", ".")
		if unrestrictedRes.ExitCode != 0 || !strings.Contains(unrestrictedRes.Stdout, "mise.lock") {
			t.Fatalf("expected rg --no-ignore-files to find mise.lock, got exit=%d out=%q err=%q", unrestrictedRes.ExitCode, unrestrictedRes.Stdout, unrestrictedRes.Stderr)
		}
	}

	copyFile(t, filepath.Join(root, ".chezmoi.toml.tmpl"), filepath.Join(h.source, ".chezmoi.toml.tmpl"))
	testkit.RunChezmoi(t, h.source, h.config, "", testkit.BaseEnv(t, h.home), "init", "--promptDefaults", "--config-path", h.config, "--persistent-state", filepath.Join(h.home, "state.boltdb"))
	cfgBytes, err := os.ReadFile(h.config)
	if err != nil {
		t.Fatal(err)
	}
	wantPager := filepath.Join(h.home, ".local/bin/delta-tty")
	if !strings.Contains(string(cfgBytes), wantPager) {
		t.Fatalf(".chezmoi.toml.tmpl did not render diff.pager=%q:\n%s", wantPager, string(cfgBytes))
	}

	nvimTTY := filepath.Join(root, "dot_local/bin/executable_nvim-tty")
	nvimRes := testkit.Run(t, testkit.RunOpts{Env: []string{"HOME=" + h.home, "PATH=/usr/bin:/bin", "TERM=dumb"}}, "sh", nvimTTY, "file.txt")
	if nvimRes.ExitCode != 1 || !strings.Contains(nvimRes.Stderr, "no interactive terminal") {
		t.Fatalf("nvim-tty with TERM=dumb = %+v, want exit 1", nvimRes)
	}

	deltaTTY := filepath.Join(root, "dot_local/bin/executable_delta-tty")
	sampleDiff := "--- a/f\n+++ b/f\n@@ -1 +1 @@\n-old\n+new\n"
	for _, extraEnv := range [][]string{
		{"TERM=dumb"},
		{"TERM=xterm-256color", "PAGER=cat"},
	} {
		env := append([]string{"HOME=" + h.home, "PATH=/usr/bin:/bin"}, extraEnv...)
		res := testkit.Run(t, testkit.RunOpts{Env: env, Stdin: sampleDiff}, "sh", deltaTTY)
		if res.ExitCode != 0 || res.Stdout != sampleDiff {
			t.Fatalf("delta-tty %v = (exit=%d out=%q err=%q), want verbatim stdin", extraEnv, res.ExitCode, res.Stdout, res.Stderr)
		}
	}
}
