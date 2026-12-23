package privacy_test

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/privacy"
)

func unsetEnv(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "")
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
}

func cleanGitEnv(home string) []string {
	drop := map[string]bool{
		"GIT_DIR":              true,
		"GIT_WORK_TREE":        true,
		"GIT_INDEX_FILE":       true,
		"GIT_COMMON_DIR":       true,
		"GIT_OBJECT_DIRECTORY": true,
		"GIT_AUTHOR_NAME":      true,
		"GIT_AUTHOR_EMAIL":     true,
		"GIT_COMMITTER_NAME":   true,
		"GIT_COMMITTER_EMAIL":  true,
	}
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if drop[k] || k == "HOME" {
			continue
		}
		env = append(env, kv)
	}
	return append(env,
		"HOME="+home,
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
	)
}

func runGit(t *testing.T, dir, home string, extraEnv []string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	cmd.Env = slices.Concat(cleanGitEnv(home), extraEnv)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
}

func writePrivFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestScanTextEmailsSSHAndTokens(t *testing.T) {
	t.Parallel()

	badEmail := "alice@" + "corp.private"
	goodEmail := "alice@fmind.dev"
	sshKey := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI" + " alice@laptop"
	tokens := []string{"secretcorp"}

	if hits := privacy.ScanText("ok.txt", goodEmail, tokens); len(hits) != 0 {
		t.Fatalf("unexpected hit on allowed email: %v", hits)
	}
	hits := privacy.ScanText("leak.txt", "mail\\n"+badEmail+"\n"+sshKey+"\nSecretCorp!\nsecretcorporation", tokens)
	joined := strings.Join(hits, "\n")
	if !strings.Contains(joined, "corp.private") {
		t.Fatalf("missing unapproved email finding: %v", hits)
	}
	if !strings.Contains(joined, "SSH key comment") {
		t.Fatalf("missing SSH comment finding: %v", hits)
	}
	if !strings.Contains(joined, "SecretCorp") {
		t.Fatalf("missing token finding: %v", hits)
	}
	if strings.Contains(joined, "secretcorporation") {
		t.Fatalf("token boundary check failed: %v", hits)
	}

	trailingEmail := "bob@" + "secret.corp"
	trailing := privacy.ScanText("dot.txt", "contact: "+trailingEmail+".", tokens)
	trailingJoined := strings.Join(trailing, "\n")
	if !strings.Contains(trailingJoined, trailingEmail) || strings.Contains(trailingJoined, trailingEmail+".") {
		t.Fatalf("trailing-dot email backtrack failed: %v", trailing)
	}

	// Case-expanding Unicode characters (İ U+0130, K U+212A) must not panic or slice tokens incorrectly.
	unicodeHits := privacy.ScanText("uni.txt", "İİİ prefix K secretcorp suffix İ", tokens)
	if !strings.Contains(strings.Join(unicodeHits, "\n"), "secretcorp") {
		t.Fatalf("unicode case-fold token detection failed: %v", unicodeHits)
	}
}

func FuzzScanText(f *testing.F) {
	f.Add("hello@example.com")
	f.Add("foo@" + "bar.corp ssh-ed25519 AAAA " + "user" + "@host")
	f.Fuzz(func(_ *testing.T, input string) {
		_ = privacy.ScanText("fuzz.txt", input, []string{"acmehost"})
	})
}

func TestWorkstationTokensExtractionAndErrors(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	dotCfg := filepath.Join(home, ".config/dot.yaml")
	writePrivFile(t, dotCfg, []byte(strings.Join([]string{
		"pull:",
		"  directories:",
		"    - ~/myclient/proj-*",
		"trust:",
		"  github_owners:",
		"    - secretorg",
		"  agy_projects:",
		"    - ~/workzone/demoapp",
		"privacy:",
		"  allowed_tokens:",
		"    - allowedtok",
		"",
	}, "\n")))
	writePrivFile(t, filepath.Join(home, ".config/dot.workprofile.yaml"), []byte("privacy:\n  allowed_tokens: []\n"))
	if err := os.MkdirAll(filepath.Join(home, ".config/gws-clientbiz"), 0o700); err != nil {
		t.Fatal(err)
	}
	internalEmail := "alice@" + "internalcorp.corp"
	tenantEmail := "bob@" + "gcptenant.org"
	writePrivFile(t, filepath.Join(home, ".config/git/config.gitprof"), []byte("[user]\n\tname = allowedtok\n\temail = "+internalEmail+"\n"))
	writePrivFile(t, filepath.Join(home, ".gemini/antigravity-cli/settings.json"), []byte(`{"gcp":{"project":"mygcpproj"}}`))
	writePrivFile(t, filepath.Join(home, ".config/gcloud/configurations/config_clientcfg"), []byte("project = clientproj\naccount = "+tenantEmail+"\n"))
	writePrivFile(t, filepath.Join(home, ".databrickscfg"), []byte("[workprof]\nhost = https://acme-ws.cloud.databricks.com\n"))

	tokens, err := privacy.WorkstationTokens(home, false, dotCfg)
	if err != nil {
		t.Fatalf("WorkstationTokens failed: %v", err)
	}
	for _, want := range []string{
		"myclient",
		"proj",
		"secretorg",
		"workzone",
		"demoapp",
		"workprofile",
		"clientbiz",
		"gitprof",
		"internalcorp",
		"mygcpproj",
		"clientcfg",
		"clientproj",
		"gcptenant",
		"workprof",
		"acme-ws",
	} {
		if !slices.Contains(tokens, want) {
			t.Fatalf("missing token %q in %v", want, tokens)
		}
	}
	if slices.Contains(tokens, "allowedtok") {
		t.Fatalf("allowed_tokens entry leaked into %v", tokens)
	}

	// Malformed settings.json fails closed.
	badAgyHome := t.TempDir()
	writePrivFile(t, filepath.Join(badAgyHome, ".gemini/antigravity-cli/settings.json"), []byte("{invalid"))
	if _, err := privacy.WorkstationTokens(badAgyHome, false, ""); err == nil {
		t.Fatal("expected error for malformed settings.json")
	}

	// Invalid dot.yaml fails closed.
	badDotHome := t.TempDir()
	badDotCfg := filepath.Join(badDotHome, ".config/dot.yaml")
	writePrivFile(t, badDotCfg, []byte("pull: [unterminated\n"))
	if _, err := privacy.WorkstationTokens(badDotHome, false, badDotCfg); err == nil {
		t.Fatal("expected error for invalid dot.yaml")
	}
}

func TestRunPrivacyJSONAndQuiet(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	clean := filepath.Join(home, "clean")
	dirty := filepath.Join(home, "dirty")
	for _, d := range []string{clean, dirty} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(clean, "a.txt"), []byte("contact: ok@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirty, "b.txt"), []byte("contact: u@"+"secret.corp\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := cli.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	err = privacy.Run(t.Context(), s, privacy.Options{Paths: []string{clean, dirty}, AsJSON: true, Quiet: true})
	if err == nil {
		t.Fatal("expected failure exit on dirty target")
	}
	var doc struct {
		Passed  bool                   `json:"passed"`
		Targets []privacy.TargetResult `json:"targets"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Passed || len(doc.Targets) != 1 || doc.Targets[0].Path != dirty {
		t.Fatalf("unexpected doc: %+v", doc)
	}
}

func TestRunPrivacyGitWorktreeCommitsSymlinksAndBinary(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, key := range []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL"} {
		unsetEnv(t, key)
	}

	writePrivFile(t, filepath.Join(home, ".config/dot.yaml"), []byte("trust:\n  github_owners:\n    - leakcorp\n"))

	repo := filepath.Join(home, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, home, nil, "init", "-q", "-b", "main")
	writePrivFile(t, filepath.Join(repo, "ok.txt"), []byte("hello ok@example.com\n"))
	runGit(t, repo, home, nil, "add", "ok.txt")
	runGit(t, repo, home, []string{
		"GIT_AUTHOR_NAME=Dev", "GIT_AUTHOR_EMAIL=author@fmind.dev",
		"GIT_COMMITTER_NAME=Dev", "GIT_COMMITTER_EMAIL=author@fmind.dev",
	}, "commit", "-q", "-m", "initial clean commit")

	devEmail := "dev@" + "corp.private"
	msgEmail := "msg@" + "corp.private"
	writePrivFile(t, filepath.Join(repo, "mise.lock"), []byte("leakcorp "+devEmail+"\n"))
	writePrivFile(t, filepath.Join(repo, "blob.bin"), []byte{0x01, 0x00, 'l', 'e', 'a', 'k', 'c', 'o', 'r', 'p'})
	if err := os.Symlink("/tmp/leakcorp-target", filepath.Join(repo, "link")); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, home, nil, "add", "mise.lock", "blob.bin", "link")
	runGit(t, repo, home, []string{
		"GIT_AUTHOR_NAME=Dev", "GIT_AUTHOR_EMAIL=" + devEmail,
		"GIT_COMMITTER_NAME=Dev", "GIT_COMMITTER_EMAIL=author@fmind.dev",
	}, "commit", "-q", "-m", "mentions leakcorp and "+msgEmail)

	// Empty unborn Git repository exercises hasGitHead returning false, "".
	unborn := filepath.Join(home, "unborn")
	if err := os.MkdirAll(unborn, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, unborn, home, nil, "init", "-q", "-b", "main")

	missing := filepath.Join(home, "does-not-exist")

	var out bytes.Buffer
	s := cli.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	if err := privacy.Run(t.Context(), s, privacy.Options{Paths: []string{repo, unborn, missing}, AsJSON: false}); err == nil {
		t.Fatal("expected failure on repo and missing dir")
	}
	text := out.String()
	for _, want := range []string{
		"TARGET",
		"FINDINGS",
		"symlink target",
		devEmail,
		msgEmail,
		"leakcorp",
		"directory not found",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in privacy text output:\n%s", want, text)
		}
	}
	if strings.Contains(text, "mise.lock") || strings.Contains(text, "blob.bin") {
		t.Fatalf("skipped lockfile or binary blob appeared in findings:\n%s", text)
	}
}

func TestRunPrivacyStagedScanAndPendingIdentity(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, key := range []string{"GIT_INDEX_FILE", "GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL"} {
		unsetEnv(t, key)
	}

	writePrivFile(t, filepath.Join(home, ".config/dot.yaml"), []byte("trust:\n  github_owners:\n    - leakcorp\n"))

	repo := filepath.Join(home, "staged-repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, home, nil, "init", "-q", "-b", "main")
	runGit(t, repo, home, nil, "config", "user.name", "Local User")
	devEmail := "dev@" + "corp.private"
	badEmail := "bad@" + "corp.private"
	runGit(t, repo, home, nil, "config", "user.email", devEmail)

	writePrivFile(t, filepath.Join(repo, "clean.txt"), []byte("hello ok@example.com\n"))
	writePrivFile(t, filepath.Join(repo, "leak.txt"), []byte("secret: "+badEmail+"\n"))
	writePrivFile(t, filepath.Join(repo, "leakcorp-note.txt"), []byte("plain text\n"))
	writePrivFile(t, filepath.Join(repo, "img.bin"), []byte{0x00, 'l', 'e', 'a', 'k', 'c', 'o', 'r', 'p'})
	runGit(t, repo, home, nil, "add", "clean.txt", "leak.txt", "leakcorp-note.txt", "img.bin")

	nonGit := filepath.Join(home, "plain")
	if err := os.MkdirAll(nonGit, 0o755); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := cli.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	if err := privacy.Run(t.Context(), s, privacy.Options{Paths: []string{repo, nonGit}, Staged: true, AsJSON: true}); err == nil {
		t.Fatal("expected failure on staged findings and non-git dir")
	}
	var doc struct {
		Passed  bool                   `json:"passed"`
		Targets []privacy.TargetResult `json:"targets"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Passed || len(doc.Targets) != 2 {
		t.Fatalf("unexpected staged doc: %+v", doc)
	}
	repoJoined := strings.Join(doc.Targets[0].Findings, "\n")
	for _, want := range []string{badEmail, "leakcorp-note.txt", devEmail} {
		if !strings.Contains(repoJoined, want) {
			t.Fatalf("missing %q in staged findings:\n%s", want, repoJoined)
		}
	}
	if strings.Contains(repoJoined, "img.bin") {
		t.Fatalf("binary blob should be skipped:\n%s", repoJoined)
	}
	nonGitJoined := strings.Join(doc.Targets[1].Findings, "\n")
	if !strings.Contains(nonGitJoined, "--staged requires a Git repository") {
		t.Fatalf("missing non-git staged error: %s", nonGitJoined)
	}
}

func TestRunPrivacyIgnoresInheritedGitDir(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", root)

	commitEnv := []string{
		"GIT_AUTHOR_NAME=Dev", "GIT_AUTHOR_EMAIL=author@fmind.dev",
		"GIT_COMMITTER_NAME=Dev", "GIT_COMMITTER_EMAIL=author@fmind.dev",
	}

	foreign := filepath.Join(root, "foreign")
	if err := os.MkdirAll(foreign, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, foreign, root, nil, "init", "-q", "-b", "main")
	writePrivFile(t, filepath.Join(foreign, "leak.txt"), []byte("contact: u@"+"secret.corp\n"))
	runGit(t, foreign, root, nil, "add", "leak.txt")
	runGit(t, foreign, root, commitEnv, "commit", "-q", "-m", "leaks u@"+"secret.corp")

	plain := filepath.Join(root, "plain")
	writePrivFile(t, filepath.Join(plain, "ok.txt"), []byte("contact: ok@example.com\n"))

	cleanRepo := filepath.Join(root, "clean-repo")
	if err := os.MkdirAll(cleanRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, cleanRepo, root, nil, "init", "-q", "-b", "main")
	writePrivFile(t, filepath.Join(cleanRepo, "ok.txt"), []byte("contact: ok@example.com\n"))
	runGit(t, cleanRepo, root, nil, "add", "ok.txt")
	runGit(t, cleanRepo, root, commitEnv, "commit", "-q", "-m", "clean commit")

	dirtyCommitRepo := filepath.Join(root, "dirty-commit-repo")
	if err := os.MkdirAll(dirtyCommitRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, dirtyCommitRepo, root, nil, "init", "-q", "-b", "main")
	writePrivFile(t, filepath.Join(dirtyCommitRepo, "ok.txt"), []byte("contact: ok@example.com\n"))
	runGit(t, dirtyCommitRepo, root, nil, "add", "ok.txt")
	commitLeak := "commit-leak@" + "secret.corp"
	runGit(t, dirtyCommitRepo, root, commitEnv, "commit", "-q", "-m", "leaks "+commitLeak)

	t.Run("git-dir-only-no-false-positive", func(t *testing.T) {
		unsetEnv(t, "GIT_WORK_TREE")
		t.Setenv("GIT_DIR", filepath.Join(foreign, ".git"))

		var out bytes.Buffer
		s := cli.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
		s.Home = root
		err := privacy.Run(t.Context(), s, privacy.Options{Paths: []string{plain, cleanRepo}, AsJSON: true})
		if err != nil {
			t.Fatalf("privacy.Run failed under inherited GIT_DIR: %v\n%s", err, out.String())
		}
		var doc struct {
			Passed  bool                   `json:"passed"`
			Targets []privacy.TargetResult `json:"targets"`
		}
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		if !doc.Passed || len(doc.Targets) != 2 || !doc.Targets[0].Passed || !doc.Targets[1].Passed {
			t.Fatalf("unexpected doc under inherited GIT_DIR: %+v", doc)
		}
	})

	t.Run("git-dir-and-work-tree-no-fail-open", func(t *testing.T) {
		t.Setenv("GIT_DIR", filepath.Join(foreign, ".git"))
		t.Setenv("GIT_WORK_TREE", foreign)

		var out bytes.Buffer
		s := cli.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
		s.Home = root
		err := privacy.Run(t.Context(), s, privacy.Options{Paths: []string{dirtyCommitRepo}, AsJSON: true})
		if err == nil {
			t.Fatalf("privacy.Run silently skipped commit leak under GIT_DIR+GIT_WORK_TREE:\n%s", out.String())
		}
		if !strings.Contains(out.String(), commitLeak) {
			t.Fatalf("expected %q in findings, got:\n%s", commitLeak, out.String())
		}
	})
}

func TestRunPrivacyStagedSkipsOversizedBinaryBlob(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, key := range []string{"GIT_INDEX_FILE", "GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL"} {
		unsetEnv(t, key)
	}

	repo := filepath.Join(home, "big-bin-repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, home, nil, "init", "-q", "-b", "main")
	runGit(t, repo, home, nil, "config", "user.name", "Dev")
	runGit(t, repo, home, nil, "config", "user.email", "dev@fmind.dev")

	// 33 MiB binary blob (contains NUL bytes) must be skipped just like working-tree scan.
	bigBin := make([]byte, 33*1024*1024)
	bigBin[0] = 0x89
	bigBin[1] = 'P'
	bigBin[2] = 'N'
	bigBin[3] = 'G'
	bigBin[4] = 0x00
	writePrivFile(t, filepath.Join(repo, "asset.bin"), bigBin)
	runGit(t, repo, home, nil, "add", "asset.bin")

	var out bytes.Buffer
	s := cli.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	if err := privacy.Run(t.Context(), s, privacy.Options{Paths: []string{repo}, Staged: true, AsJSON: true}); err != nil {
		t.Fatalf("staged scan should skip oversized binary blob, got err=%v\n%s", err, out.String())
	}
}
