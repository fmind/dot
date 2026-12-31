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
		res := testkit.Run(t, testkit.RunOpts{Env: env}, git, "-C", repo, "config", "--list", "-z")
		if res.ExitCode != 0 {
			t.Fatalf("%s git config --list -z failed (%d): %s", tc.dir, res.ExitCode, res.Stderr)
		}
		got := make(map[string]string)
		for entry := range strings.SplitSeq(res.Stdout, "\x00") {
			if k, v, ok := strings.Cut(entry, "\n"); ok {
				got[strings.ToLower(k)] = v
			}
		}
		for _, kv := range []struct {
			k, want string
		}{
			{"user.email", tc.email},
			{"user.name", tc.name},
		} {
			if val := got[strings.ToLower(kv.k)]; val != kv.want {
				t.Fatalf("%s %s = %q, want %q", tc.dir, kv.k, val, kv.want)
			}
		}
		for _, kv := range []struct {
			k, want string
		}{
			{"user.signingkey", tc.key},
			{"gpg.ssh.allowedSignersFile", tc.signers},
		} {
			pathRes := testkit.Run(t, testkit.RunOpts{Env: env}, git, "-C", repo, "config", "--type=path", kv.k)
			if pathRes.ExitCode != 0 || strings.TrimSpace(pathRes.Stdout) != kv.want {
				t.Fatalf("%s %s = %q (exit %d), want %q", tc.dir, kv.k, strings.TrimSpace(pathRes.Stdout), pathRes.ExitCode, kv.want)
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

func TestGlobalGitIgnoreLocalAgentFiles(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	git := testkit.RequireNativeBinary(t, "git")
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	repo := filepath.Join(tmp, "repo")
	ignorePath := filepath.Join(home, ".config", "git", "ignore")
	testkit.CopyFile(t, filepath.Join(root, "dot_config/git/ignore"), ignorePath)
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	env := testkit.BaseEnv(t, home, "GIT_CONFIG_GLOBAL="+filepath.Join(home, ".gitconfig"), "GIT_CONFIG_NOSYSTEM=1")
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if res := testkit.Run(t, testkit.RunOpts{Env: env, Timeout: 10 * time.Second}, git, "init", "-q", repo); res.ExitCode != 0 {
		t.Fatalf("git init failed: %s", res.Stderr)
	}
	for _, rel := range []string{
		"AGENTS.md",
		".agents/LOCAL.md",
		".agents/skills/local-demo/SKILL.md",
		".agents/skills/shared/SKILL.md",
	} {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("test\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	extSkill := filepath.Join(tmp, "ext-skill")
	if err := os.MkdirAll(extSkill, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(extSkill, filepath.Join(repo, ".agents/skills/local-link")); err != nil {
		t.Fatal(err)
	}

	for _, wantIgnored := range []string{
		".agents/LOCAL.md",
		".agents/skills/local-demo/SKILL.md",
		".agents/skills/local-link",
	} {
		res := testkit.Run(t, testkit.RunOpts{Dir: repo, Env: env, Timeout: 10 * time.Second}, git, "check-ignore", "-q", wantIgnored)
		if res.ExitCode != 0 {
			t.Fatalf("expected %s to be globally gitignored (exit %d): %s", wantIgnored, res.ExitCode, res.Stderr)
		}
	}
	for _, wantTracked := range []string{
		"AGENTS.md",
		".agents/skills/shared/SKILL.md",
	} {
		res := testkit.Run(t, testkit.RunOpts{Dir: repo, Env: env, Timeout: 10 * time.Second}, git, "check-ignore", "-q", wantTracked)
		if res.ExitCode != 1 {
			t.Fatalf("expected %s not to be gitignored (exit %d): %s", wantTracked, res.ExitCode, res.Stderr)
		}
	}
}

func TestChezmoiTOMLPreservesHostLocalDataOverrides(t *testing.T) {
	t.Parallel()
	h := newHarnessEnv(t)
	testkit.CopyFile(t, filepath.Join(testkit.RepoRoot(t), ".chezmoi.toml.tmpl"), filepath.Join(h.source, ".chezmoi.toml.tmpl"))
	if err := os.WriteFile(h.config, []byte("[data]\ngit_name = \"Ada\"\ngit_email = \"ada@work.example\"\ngit_personal_email = \"ada@personal.example\"\ngit_personal_name = \"Ada (Personal)\"\ngit_personal_signing_key = \"~/.ssh/id_ed25519_signing_fmind\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := []string{"HOME=" + h.home, "PATH=" + os.Getenv("PATH")}
	testkit.RunChezmoi(t, h.source, h.config, "", env, "init", "--promptDefaults", "--config-path", h.config, "--persistent-state", filepath.Join(h.home, "state.boltdb"))
	parsed := testkit.ReadTOMLMap(t, h.config)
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
		testkit.CopyFile(t, filepath.Join(testkit.RepoRoot(t), "run_after_setup.sh"), filepath.Join(source, "run_after_setup.sh"))
		if err := os.Chmod(filepath.Join(source, "run_after_setup.sh"), 0o755); err != nil {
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
		want := []string{"trust", "all", source}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Fatalf("%q mismatch (-want +got):\n%s", name, diff)
		}
	}
}

func TestAgentPagerAndSearchHygiene(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	h := newHarnessEnv(t)

	if rgBin, ok := testkit.NativeBinary("rg"); ok {
		fdIgnoreBytes, err := os.ReadFile(filepath.Join(root, "dot_config/fd/ignore"))
		if err != nil {
			t.Fatal(err)
		}
		rgBytes, err := os.ReadFile(filepath.Join(root, "dot_config/ripgrep/config"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(h.home, ".config/fd"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(h.home, ".config/fd/ignore"), fdIgnoreBytes, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(".config/fd/ignore", filepath.Join(h.home, ".ignore")); err != nil {
			t.Fatal(err)
		}
		rgCfg := filepath.Join(h.home, "ripgreprc")
		if err := os.WriteFile(rgCfg, rgBytes, 0o600); err != nil {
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
		if res := testkit.Run(t, testkit.RunOpts{Dir: scanDir, Env: env}, rgBin, "needle_lock_token", "."); res.ExitCode == 0 {
			t.Fatalf("expected rg with config to skip mise.lock by default, got: %s", res.Stdout)
		}
		if res := testkit.Run(t, testkit.RunOpts{Dir: scanDir, Env: env}, rgBin, "--no-ignore-dot", "needle_lock_token", "."); res.ExitCode != 0 || !strings.Contains(res.Stdout, "mise.lock") {
			t.Fatalf("expected rg --no-ignore-dot to find mise.lock, got exit=%d out=%q err=%q", res.ExitCode, res.Stdout, res.Stderr)
		}
	}

	nvimTTY := filepath.Join(root, "dot_local/bin/executable_nvim-tty")
	deltaTTY := filepath.Join(root, "dot_local/bin/executable_delta-tty")
	stubs := filepath.Join(h.home, "stubs")
	testkit.WriteExecutable(t, filepath.Join(stubs, "nvim"), "#!/bin/sh\nprintf 'NVIM:%s\\n' \"$*\"\n", 0o755)
	testkit.WriteExecutable(t, filepath.Join(stubs, "delta"), "#!/bin/sh\nprintf 'DELTA:%s|' \"$*\"\ncat\n", 0o755)

	pipePath := stubs + string(os.PathListSeparator) + "/usr/bin:/bin"
	nvimRes := testkit.Run(t, testkit.RunOpts{Env: []string{"HOME=" + h.home, "PATH=" + pipePath, "TERM=xterm-256color"}}, "sh", nvimTTY, "file.txt")
	if nvimRes.ExitCode != 1 || !strings.Contains(nvimRes.Stderr, "no interactive terminal") {
		t.Fatalf("nvim-tty without PTY = %+v, want exit 1", nvimRes)
	}
	sampleDiff := "--- a/f\n+++ b/f\n@@ -1 +1 @@\n-old\n+new\n"
	pipeDelta := testkit.Run(t, testkit.RunOpts{Env: []string{"HOME=" + h.home, "PATH=" + pipePath, "TERM=xterm-256color"}, Stdin: sampleDiff}, "sh", deltaTTY)
	if pipeDelta.ExitCode != 0 || pipeDelta.Stdout != sampleDiff {
		t.Fatalf("delta-tty without PTY = (exit=%d out=%q err=%q), want verbatim stdin", pipeDelta.ExitCode, pipeDelta.Stdout, pipeDelta.Stderr)
	}
}
