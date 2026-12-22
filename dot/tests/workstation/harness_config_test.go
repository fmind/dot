package workstation_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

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

func TestJJIdentityAndPersonalOverridePrecedence(t *testing.T) {
	t.Parallel()
	h := newHarnessEnv(t)
	if err := os.WriteFile(h.config, []byte("[data]\ngit_name = \"Ada\"\ngit_email = \"ada@work.example\"\ngit_personal_email = \"ada@personal.example\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mainPath := filepath.Join(h.home, "jj-main.toml")
	if err := os.WriteFile(mainPath, []byte(h.render(t, "dot_config/jj/config.toml.tmpl")), 0o600); err != nil {
		t.Fatal(err)
	}
	parsedMain := readTOMLMap(t, mainPath)
	gitMap, _ := parsedMain["git"].(map[string]any)
	uiMap, _ := parsedMain["ui"].(map[string]any)
	if _, ok := gitMap["colocate"]; ok {
		t.Fatal("unexpected git.colocate")
	}
	if _, ok := uiMap["default-command"]; ok {
		t.Fatal("unexpected ui.default-command")
	}
	if _, ok := uiMap["editor"]; ok {
		t.Fatal("unexpected ui.editor")
	}
	showSigs, _ := uiMap["show-cryptographic-signatures"].(bool)
	if uiMap["diff-formatter"] != ":git" || uiMap["pager"] != ":builtin" || !showSigs {
		t.Fatalf("unexpected ui map: %v", uiMap)
	}
	if _, ok := gitMap["private-commits"]; !ok {
		t.Fatal("missing git.private-commits")
	}
	if _, ok := parsedMain["--scope"]; !ok {
		t.Fatal("missing --scope")
	}
	personalSigners := filepath.Join(h.home, ".config/git/allowed_signers")
	signing, _ := parsedMain["signing"].(map[string]any)
	backends, _ := signing["backends"].(map[string]any)
	ssh, _ := backends["ssh"].(map[string]any)
	if ssh["allowed-signers"] != personalSigners {
		t.Fatalf("allowed-signers = %v, want %q", ssh["allowed-signers"], personalSigners)
	}
	if _, ok := signing["key"]; ok {
		t.Fatal("unexpected signing.key when key missing")
	}

	personalPath := filepath.Join(h.home, "jj-personal.toml")
	if err := os.WriteFile(personalPath, []byte(h.render(t, "dot_config/jj/conf.d/zz-personal.toml.tmpl")), 0o600); err != nil {
		t.Fatal(err)
	}
	parsedPersonal := readTOMLMap(t, personalPath)
	pSign, _ := parsedPersonal["signing"].(map[string]any)
	pBack, _ := pSign["backends"].(map[string]any)
	pSSH, _ := pBack["ssh"].(map[string]any)
	if pSign["behavior"] != "drop" || pSSH["allowed-signers"] != personalSigners {
		t.Fatalf("unexpected personal signing: %v", pSign)
	}

	jj, ok := testkit.NativeBinary("jj")
	if !ok {
		t.Skip("jj native validation requires the workstation tool")
	}
	jjDir := filepath.Join(h.home, ".config/jj")
	confD := filepath.Join(jjDir, "conf.d")
	if err := os.MkdirAll(confD, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(h.home, ".ssh"), 0o755); err != nil {
		t.Fatal(err)
	}
	signingKey := filepath.Join(h.home, ".ssh/id_ed25519_signing")
	if err := os.WriteFile(signingKey, []byte("fixture\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(jjDir, "config.toml"), []byte(h.render(t, "dot_config/jj/config.toml.tmpl")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(confD, "zz-personal.toml"), []byte(h.render(t, "dot_config/jj/conf.d/zz-personal.toml.tmpl")), 0o600); err != nil {
		t.Fatal(err)
	}
	corpKey := filepath.Join(h.home, "corp_key")
	corpSigners := filepath.Join(h.home, "corp_signers")
	localTOML := "[user]\nemail = \"ada@local-work.example\"\nname = \"Ada (Corp)\"\n[signing]\nbehavior = \"own\"\nbackend = \"gpg\"\nkey = \"" + corpKey + "\"\n[signing.backends.ssh]\nallowed-signers = \"" + corpSigners + "\"\n"
	if err := os.WriteFile(filepath.Join(confD, "local.toml"), []byte(localTOML), 0o600); err != nil {
		t.Fatal(err)
	}
	env := testkit.EnvWithout(testkit.BaseEnv(t, h.home, "XDG_CONFIG_HOME="+filepath.Join(h.home, ".config")), "JJ_CONFIG")
	for _, tc := range []struct {
		dir, email, name, backend, key, signers string
	}{
		{"fmind/project", "ada@personal.example", "Ada", "ssh", signingKey, personalSigners},
		{"source", "ada@personal.example", "Ada", "ssh", signingKey, personalSigners},
		{"work/project", "ada@local-work.example", "Ada (Corp)", "gpg", corpKey, corpSigners},
	} {
		repo := filepath.Join(h.home, tc.dir)
		if err := os.MkdirAll(repo, 0o755); err != nil {
			t.Fatal(err)
		}
		if res := testkit.Run(t, testkit.RunOpts{Env: testkit.EnvWith(env, "JJ_CONFIG=")}, jj, "git", "init", repo); res.ExitCode != 0 {
			t.Fatalf("jj git init %s failed: %s", repo, res.Stderr)
		}
		for k, want := range map[string]string{
			"user.email":                           tc.email,
			"user.name":                            tc.name,
			"signing.backend":                      tc.backend,
			"signing.key":                          tc.key,
			"signing.backends.ssh.allowed-signers": tc.signers,
		} {
			res := testkit.Run(t, testkit.RunOpts{Env: env}, jj, "-R", repo, "config", "get", k)
			if res.ExitCode != 0 || strings.TrimSpace(res.Stdout) != want {
				t.Fatalf("%s %s = %q (exit %d), want %q", tc.dir, k, strings.TrimSpace(res.Stdout), res.ExitCode, want)
			}
		}
	}

	personalKey := filepath.Join(h.home, ".ssh/id_ed25519_signing_fmind")
	if err := os.WriteFile(h.config, []byte("[data]\ngit_name = \"Ada\"\ngit_email = \"ada@work.example\"\ngit_personal_email = \"ada@personal.example\"\ngit_personal_name = \"Ada (Personal)\"\ngit_personal_signing_key = \"~/.ssh/id_ed25519_signing_fmind\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(confD, "zz-personal.toml"), []byte(h.render(t, "dot_config/jj/conf.d/zz-personal.toml.tmpl")), 0o600); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{"user.name": "Ada (Personal)", "signing.behavior": "drop"} {
		res := testkit.Run(t, testkit.RunOpts{Env: env}, jj, "-R", filepath.Join(h.home, "fmind/project"), "config", "get", k)
		if res.ExitCode != 0 || strings.TrimSpace(res.Stdout) != want {
			t.Fatalf("%s = %q, want %q", k, strings.TrimSpace(res.Stdout), want)
		}
	}
	if err := os.WriteFile(personalKey, []byte("personal-fixture\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(confD, "zz-personal.toml"), []byte(h.render(t, "dot_config/jj/conf.d/zz-personal.toml.tmpl")), 0o600); err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]string{"fmind/project": personalKey, "work/project": corpKey} {
		res := testkit.Run(t, testkit.RunOpts{Env: env}, jj, "-R", filepath.Join(h.home, dir), "config", "get", "signing.key")
		if res.ExitCode != 0 || strings.TrimSpace(res.Stdout) != want {
			t.Fatalf("%s signing.key = %q, want %q", dir, strings.TrimSpace(res.Stdout), want)
		}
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
		if !slices.Equal(got, want) {
			t.Fatalf("%q: got %v, want %v", name, got, want)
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
	rgRendered := h.render(t, "dot_config/ripgrep/config.tmpl")
	for _, line := range []string{
		"--glob=!*.map",
		"--glob=!*.min.css",
		"--glob=!*.min.js",
		"--glob=!flake.lock",
		"--glob=!lazy-lock.json",
		"--max-columns=500",
		"--max-columns-preview",
	} {
		if !strings.Contains(rgRendered, line) {
			t.Fatalf("ripgrep config missing %s", line)
		}
	}
	if err := os.WriteFile(h.config, []byte("[data]\ngit_name = \"Ada\"\ngit_email = \"ada@example.com\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	jjRendered := h.render(t, "dot_config/jj/config.toml.tmpl")
	jjPath := filepath.Join(h.home, "jj-pty.toml")
	if err := os.WriteFile(jjPath, []byte(jjRendered), 0o600); err != nil {
		t.Fatal(err)
	}
	parsedJJ := readTOMLMap(t, jjPath)
	scopes, _ := parsedJJ["--scope"].([]any)
	if len(scopes) != 1 {
		t.Fatalf("expected 1 --scope entry, got %v", scopes)
	}
	scope0, _ := scopes[0].(map[string]any)
	ui, _ := scope0["ui"].(map[string]any)
	pager, _ := ui["pager"].([]any)
	if len(pager) < 3 || pager[0] != "sh" || pager[1] != "-c" {
		t.Fatalf("unexpected pager: %v", pager)
	}
	pagerCmd, _ := pager[2].(string)
	for _, token := range []string{"PAGER", "TERM", "delta --paging=never"} {
		if !strings.Contains(pagerCmd, token) {
			t.Fatalf("pager cmd missing %q: %s", token, pagerCmd)
		}
	}

	jj, ok := testkit.NativeBinary("jj")
	if !ok {
		t.Skip("jj native validation requires the workstation tool")
	}
	repo := filepath.Join(h.home, "jj-pty-repo")
	if res := testkit.Run(t, testkit.RunOpts{}, jj, "git", "init", repo); res.ExitCode != 0 {
		t.Fatalf("jj git init failed: %s", res.Stderr)
	}
	if err := os.WriteFile(filepath.Join(repo, "sample.txt"), []byte("alpha\nbeta\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	py := testkit.RequireNativeBinary(t, "python3")
	ptyHelper := `import os, pty, subprocess, sys
master, slave = pty.openpty()
proc = subprocess.Popen(sys.argv[1:], stdin=slave, stdout=slave, stderr=slave, close_fds=True)
os.close(slave)
chunks = []
while True:
    try:
        data = os.read(master, 65536)
        if not data:
            break
        chunks.append(data)
    except OSError:
        break
os.close(master)
proc.wait(timeout=10)
sys.stdout.buffer.write(b"".join(chunks))
raise SystemExit(proc.returncode)
`
	res := testkit.Run(t, testkit.RunOpts{
		Dir: repo,
		Env: testkit.BaseEnv(t, h.home, "JJ_CONFIG="+jjPath, "PAGER=cat", "TERM=dumb"),
	}, py, "-I", "-c", ptyHelper, jj, "diff")
	if res.ExitCode != 0 {
		t.Fatalf("jj diff under PTY failed (%d): %s%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	if !strings.Contains(res.Stdout, "diff --git") || strings.Contains(res.Stdout, "────") {
		t.Fatalf("unexpected jj diff output:\n%s", res.Stdout)
	}
}
