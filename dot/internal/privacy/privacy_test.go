package privacy_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/privacy"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func unsetEnv(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "")
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
}

func runGit(t *testing.T, dir, home string, extraEnv []string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	cmd.Env = testkit.EnvWith(testkit.CleanGitEnv(home, ""), extraEnv...)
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
	writePrivFile(t, filepath.Join(home, ".config/git/config.gitprof"), []byte("[user]\n\temail = "+internalEmail+"\n[credential]\n\tuser = allowedtok\n"))
	writePrivFile(t, filepath.Join(home, ".gemini/antigravity-cli/settings.json"), []byte(`{"gcp":{"project":"mygcpproj"}}`))
	writePrivFile(t, filepath.Join(home, ".config/gcloud/configurations/config_clientcfg"), []byte("project = clientproj\naccount = "+tenantEmail+"\n"))
	writePrivFile(t, filepath.Join(home, ".databrickscfg"), []byte("[workprof]\nhost = https://acme-ws.cloud.databricks.com\n"))

	// Without allowed_tokens, allowedtok must be extracted from git config.
	rawHome := t.TempDir()
	writePrivFile(t, filepath.Join(rawHome, ".config/git/config.gitprof"), []byte("[user]\n\temail = "+internalEmail+"\n[credential]\n\tuser = allowedtok\n"))
	rawTokens, err := privacy.WorkstationTokens(rawHome, false, "")
	if err != nil {
		t.Fatalf("WorkstationTokens(raw) failed: %v", err)
	}
	if !slices.Contains(rawTokens, "allowedtok") {
		t.Fatalf("expected allowedtok to be extracted without allowlist, got %v", rawTokens)
	}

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

	// YAML aliases and excessive nesting in dot.yaml fail closed.
	aliasHome := t.TempDir()
	aliasCfg := filepath.Join(aliasHome, ".config/dot.yaml")
	writePrivFile(t, aliasCfg, []byte("pull: &p\n  directories: [~/a]\nother: *p\n"))
	if _, err := privacy.WorkstationTokens(aliasHome, false, aliasCfg); err == nil {
		t.Fatal("expected error for YAML alias in dot.yaml")
	}
	nestHome := t.TempDir()
	nestCfg := filepath.Join(nestHome, ".config/dot.yaml")
	writePrivFile(t, nestCfg, []byte("a: "+strings.Repeat("[", 70)+strings.Repeat("]", 70)+"\n"))
	if _, err := privacy.WorkstationTokens(nestHome, false, nestCfg); err == nil {
		t.Fatal("expected error for deeply nested dot.yaml")
	}
}

func TestRunPrivacyPropagatesCanceledContext(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	if err := privacy.Run(ctx, s, privacy.Options{Paths: []string{home}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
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
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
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
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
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
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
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
		s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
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
		s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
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

func TestRunPrivacyRealGitEmptyBlobCorruptHead(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, key := range []string{"GIT_INDEX_FILE", "GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL", "EMAIL"} {
		unsetEnv(t, key)
	}

	emptyRepo := filepath.Join(home, "empty-staged")
	if err := os.MkdirAll(emptyRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, emptyRepo, home, nil, "init", "-q", "-b", "main")
	runGit(t, emptyRepo, home, nil, "config", "user.useConfigOnly", "true")
	writePrivFile(t, filepath.Join(emptyRepo, "empty.txt"), nil)
	runGit(t, emptyRepo, home, nil, "add", "empty.txt")

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	if err := privacy.Run(t.Context(), s, privacy.Options{Paths: []string{emptyRepo}, Staged: true, AsJSON: true}); err != nil {
		t.Fatalf("empty staged file with unknown identity should pass, got err=%v\n%s", err, out.String())
	}

	corruptRepo := filepath.Join(home, "corrupt-head")
	if err := os.MkdirAll(corruptRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, corruptRepo, home, nil, "init", "-q", "-b", "main")
	writePrivFile(t, filepath.Join(corruptRepo, ".git/refs/heads/main"), []byte("not-a-valid-sha\n"))
	out.Reset()
	err := privacy.Run(t.Context(), s, privacy.Options{Paths: []string{corruptRepo}, AsJSON: true})
	if err == nil || !strings.Contains(out.String(), "rev-parse HEAD") {
		t.Fatalf("expected corrupt HEAD finding, got err=%v out=%s", err, out.String())
	}
}

func TestRunPrivacyStagedAndGitEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("fake_runner_protocol_errors", func(t *testing.T) {
		t.Parallel()
		home := t.TempDir()
		repo := filepath.Join(home, "fake-repo")
		if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}

		// inspectStagedBlob: missing, malformed headers, oversized text, cat-file error and nonzero exit.
		stagedCases := []struct {
			name    string
			batch   runner.CommandResult
			blob    runner.CommandResult
			blobErr error
			want    string
		}{
			{
				name:  "missing_blob",
				batch: runner.CommandResult{Stdout: "1111111111111111111111111111111111111111 missing\n"},
				want:  "unreadable staged blob (missing)",
			},
			{
				name:  "bad_header_fields",
				batch: runner.CommandResult{Stdout: "bad header\n"},
				want:  "unexpected git cat-file header",
			},
			{
				name:  "bad_header_size",
				batch: runner.CommandResult{Stdout: "1111111111111111111111111111111111111111 blob nope\n"},
				want:  "unexpected git cat-file header",
			},
			{
				name:  "oversized_text_blob",
				batch: runner.CommandResult{Stdout: "1111111111111111111111111111111111111111 blob 40000000\n"},
				blob:  runner.CommandResult{Stdout: "plaintext header without nul"},
				want:  "staged text blob exceeds size limit",
			},
			{
				name:    "cat_file_batch_runner_error",
				batch:   runner.CommandResult{Stdout: "1111111111111111111111111111111111111111 blob 5\n"},
				blobErr: errors.New("boom"),
				want:    "cat-file --batch",
			},
			{
				name:  "cat_file_batch_nonzero",
				batch: runner.CommandResult{Stdout: "1111111111111111111111111111111111111111 blob 5\n"},
				blob:  runner.CommandResult{ReturnCode: 128, Stderr: "corrupt object"},
				want:  "corrupt object",
			},
		}
		for _, tc := range stagedCases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				var out bytes.Buffer
				s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
				s.Home = home
				s.Runner = &testkit.FakeRunner{
					RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
						joined := strings.Join(args, " ")
						switch {
						case strings.Contains(joined, "rev-parse --is-inside-work-tree"):
							return runner.CommandResult{Stdout: "true\n"}, nil
						case strings.Contains(joined, " var "):
							return runner.CommandResult{ReturnCode: 128, Stderr: "identity unknown"}, nil
						case strings.Contains(joined, "diff --cached --raw"):
							return runner.CommandResult{Stdout: ":000000 100644 0000000000000000000000000000000000000000 1111111111111111111111111111111111111111 A\x00big.txt\x00"}, nil
						case strings.Contains(joined, "cat-file --batch-check"):
							return tc.batch, nil
						case strings.Contains(joined, "cat-file --batch"):
							return tc.blob, tc.blobErr
						case strings.Contains(joined, "cat-file blob"):
							return tc.blob, tc.blobErr
						default:
							return runner.CommandResult{}, nil
						}
					},
				}
				err := privacy.Run(t.Context(), s, privacy.Options{Paths: []string{repo}, Staged: true, AsJSON: true})
				if err == nil || !strings.Contains(out.String(), tc.want) {
					t.Fatalf("case %s: expected %q, got err=%v out=%s", tc.name, tc.want, err, out.String())
				}
			})
		}

		// scanPendingGitIdentity malformed output and non-128 failure.
		for name, varRes := range map[string]struct {
			res  runner.CommandResult
			want string
		}{
			"missing_gt":   {runner.CommandResult{Stdout: "Dev <dev@fmind.dev\n"}, "unexpected git var output"},
			"missing_lt":   {runner.CommandResult{Stdout: "Dev dev@fmind.dev>\n"}, "unexpected git var output"},
			"nonzero_fail": {runner.CommandResult{ReturnCode: 2, Stderr: "bad config"}, "bad config"},
		} {
			t.Run("git_var_"+name, func(t *testing.T) {
				t.Parallel()
				var out bytes.Buffer
				s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
				s.Home = home
				s.Runner = &testkit.FakeRunner{
					RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
						joined := strings.Join(args, " ")
						switch {
						case strings.Contains(joined, "rev-parse --is-inside-work-tree"):
							return runner.CommandResult{Stdout: "true\n"}, nil
						case strings.Contains(joined, "var GIT_AUTHOR_IDENT"):
							return varRes.res, nil
						case strings.Contains(joined, "var GIT_COMMITTER_IDENT"):
							return runner.CommandResult{ReturnCode: 128, Stderr: "unable to auto-detect"}, nil
						default:
							return runner.CommandResult{}, nil
						}
					},
				}
				err := privacy.Run(t.Context(), s, privacy.Options{Paths: []string{repo}, Staged: true, AsJSON: true})
				if err == nil || !strings.Contains(out.String(), varRes.want) {
					t.Fatalf("git_var %s: expected %q, got err=%v out=%s", name, varRes.want, err, out.String())
				}
			})
		}

		// hasGitHead corrupt ref and rev-parse error paths.
		for name, fn := range map[string]struct {
			run  func(args []string, _ runner.RunOptions) (runner.CommandResult, error)
			want string
		}{
			"corrupt_ref_exit_zero": {
				run: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
					joined := strings.Join(args, " ")
					switch {
					case strings.Contains(joined, "rev-parse --is-inside-work-tree"):
						return runner.CommandResult{Stdout: "true\n"}, nil
					case strings.Contains(joined, "rev-parse --verify"):
						return runner.CommandResult{ReturnCode: 1}, nil
					case strings.Contains(joined, "symbolic-ref"):
						return runner.CommandResult{Stdout: "refs/heads/main\n"}, nil
					case strings.Contains(joined, "show-ref"):
						return runner.CommandResult{ReturnCode: 0}, nil
					default:
						return runner.CommandResult{}, nil
					}
				},
				want: "corrupt ref",
			},
			"rev_parse_head_error": {
				run: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
					joined := strings.Join(args, " ")
					switch {
					case strings.Contains(joined, "rev-parse --is-inside-work-tree"):
						return runner.CommandResult{Stdout: "true\n"}, nil
					case strings.Contains(joined, "rev-parse --verify"):
						return runner.CommandResult{ReturnCode: 128, Stderr: "fatal: bad repo"}, nil
					default:
						return runner.CommandResult{}, nil
					}
				},
				want: "fatal: bad repo",
			},
			"symbolic_ref_error": {
				run: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
					joined := strings.Join(args, " ")
					switch {
					case strings.Contains(joined, "rev-parse --is-inside-work-tree"):
						return runner.CommandResult{Stdout: "true\n"}, nil
					case strings.Contains(joined, "rev-parse --verify"):
						return runner.CommandResult{ReturnCode: 1}, nil
					case strings.Contains(joined, "symbolic-ref"):
						return runner.CommandResult{ReturnCode: 128, Stderr: "bad symref"}, nil
					default:
						return runner.CommandResult{}, nil
					}
				},
				want: "bad symref",
			},
		} {
			t.Run("head_"+name, func(t *testing.T) {
				t.Parallel()
				var out bytes.Buffer
				s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
				s.Home = home
				s.Runner = &testkit.FakeRunner{RunFn: fn.run}
				err := privacy.Run(t.Context(), s, privacy.Options{Paths: []string{repo}, AsJSON: true})
				if err == nil || !strings.Contains(out.String(), fn.want) {
					t.Fatalf("head %s: expected %q, got err=%v out=%s", name, fn.want, err, out.String())
				}
			})
		}
	})

	t.Run("workstation_tokens_config_edges", func(t *testing.T) {
		t.Parallel()
		home := t.TempDir()
		missingCfg := filepath.Join(home, "missing.yaml")
		if _, err := privacy.WorkstationTokens(home, false, missingCfg); err == nil || !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected wrapped os.ErrNotExist error, got %v", err)
		}

		seqHome := t.TempDir()
		seqCfg := filepath.Join(seqHome, "dot.yaml")
		writePrivFile(t, seqCfg, []byte("- a\n- b\n"))
		if _, err := privacy.WorkstationTokens(seqHome, false, seqCfg); err == nil || !strings.Contains(err.Error(), "must be a mapping") {
			t.Fatalf("expected mapping validation error, got %v", err)
		}

		// Mistyped field or unknown key in sibling dot.*.yaml fails closed instead of silently dropping tokens.
		for name, body := range map[string]string{
			"scalar_dirs": "pull:\n  directories: ~/acme-corp\n",
			"unknown_key": "pull:\n  dirs: [~/acme-corp]\n",
		} {
			pHome := t.TempDir()
			writePrivFile(t, filepath.Join(pHome, ".config/dot.work.yaml"), []byte(body))
			if _, err := privacy.WorkstationTokens(pHome, false, ""); err == nil || !strings.Contains(err.Error(), "validation error") {
				t.Fatalf("profile %s: expected validation error, got %v", name, err)
			}
		}

		// Dangling symlinks in dot.yaml, dot.*.yaml, and git config fail closed.
		for name, rel := range map[string]string{
			"dot_yaml": ".config/dot.yaml",
			"dot_work": ".config/dot.work.yaml",
			"git_work": ".config/git/config.work",
		} {
			sHome := t.TempDir()
			link := filepath.Join(sHome, rel)
			if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(sHome, "missing"), link); err != nil {
				t.Fatal(err)
			}
			if _, err := privacy.WorkstationTokens(sHome, false, ""); err == nil || !strings.Contains(err.Error(), "broken symlink") {
				t.Fatalf("dangling %s: expected broken symlink error, got %v", name, err)
			}
		}

		dbHome := t.TempDir()
		writePrivFile(t, filepath.Join(dbHome, ".databrickscfg"), []byte("[bad]\nhost = http://[::1\n"))
		if _, err := privacy.WorkstationTokens(dbHome, false, ""); err == nil || !strings.Contains(err.Error(), "invalid host URL") {
			t.Fatalf("expected invalid host URL error, got %v", err)
		}
	})

	t.Run("run_fails_fast_on_broken_config_without_stdout", func(t *testing.T) {
		t.Parallel()
		home := t.TempDir()
		writePrivFile(t, filepath.Join(home, ".config/dot.work.yaml"), []byte("pull:\n  dirs: [~/acme]\n"))
		target := filepath.Join(home, "repo")
		writePrivFile(t, filepath.Join(target, "a.txt"), []byte("clean\n"))
		var out bytes.Buffer
		s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
		s.Home = home
		if err := privacy.Run(t.Context(), s, privacy.Options{Paths: []string{target}, AsJSON: true}); err == nil {
			t.Fatal("expected privacy.Run to fail fast on invalid dot.work.yaml")
		}
		if out.Len() != 0 {
			t.Fatalf("expected empty stdout on fail-fast config error, got %q", out.String())
		}
	})
}

func TestRunPrivacyExplicitEmptyConfigIgnoresEnv(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DOT_CONFIG_PATH", filepath.Join(home, "missing.yaml"))
	target := filepath.Join(home, "clean")
	writePrivFile(t, filepath.Join(target, "a.txt"), []byte("ok@example.com\n"))
	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	s.ConfigExplicit = true
	if err := privacy.Run(t.Context(), s, privacy.Options{Paths: []string{target}, AsJSON: true}); err != nil {
		t.Fatalf("expected explicit empty --config to ignore DOT_CONFIG_PATH, got %v", err)
	}
}

func TestEscapedBackslashAndCanceledAcquireFD(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := filepath.Join(home, "esc")
	email := "alice@" + "secret.corp"
	writePrivFile(t, filepath.Join(dir, "msg.txt"), []byte(`foo\\n`+email+"\n"))

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	if err := privacy.Run(t.Context(), s, privacy.Options{Paths: []string{dir}, AsJSON: true}); err == nil {
		t.Fatalf("expected email after even backslash \\\\n to be caught, got clean output: %s", out.String())
	}
	if !strings.Contains(out.String(), email) {
		t.Fatalf("missing %q in output:\n%s", email, out.String())
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := privacy.Run(ctx, s, privacy.Options{Paths: []string{dir}, AsJSON: true}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestPrivacyDenyTokensAllowedDomainsHarvestingAndNestedLocks(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	writePrivFile(t, filepath.Join(home, ".config/dot.yaml"), []byte(strings.Join([]string{
		"privacy:",
		"  deny_tokens:",
		"    - ab",
		"  allowed_email_domains:",
		"    - custom.org",
		"",
	}, "\n")))
	writePrivFile(t, filepath.Join(home, ".aws/config"), []byte("[profile awsclient]\nsso_start_url = https://my-aws-sso.awsapps.com/start\nsso_account_id = 123456789012\n"))
	writePrivFile(t, filepath.Join(home, ".kube/config"), []byte("clusters:\n- name: gke-prod-eu\n  cluster:\n    server: https://k8s.clientcloud.internal:6443\ncontexts:\n- name: ctx-alpha\n"))
	writePrivFile(t, filepath.Join(home, ".ssh/config"), []byte("Host bastion-prod *\n  HostName jump.internalcorp.net\n"))

	tokens, err := privacy.WorkstationTokens(home, false, "")
	if err != nil {
		t.Fatalf("WorkstationTokens failed: %v", err)
	}
	for _, want := range []string{"ab", "awsclient", "my-aws-sso", "123456789012", "gke-prod-eu", "clientcloud", "ctx-alpha", "bastion-prod", "internalcorp"} {
		if !slices.Contains(tokens, want) {
			t.Fatalf("missing harvested/denied token %q in %v", want, tokens)
		}
	}

	allowedEmail := "dev@" + "custom.org"
	target := filepath.Join(home, "proj")
	writePrivFile(t, filepath.Join(target, "sub/go.sum"), []byte("ab alice@fmind.dev\n"))
	writePrivFile(t, filepath.Join(target, "ok.txt"), []byte(allowedEmail+"\n"))
	writePrivFile(t, filepath.Join(target, "leak.txt"), []byte("client ab and old@fmind.dev\n"))
	writePrivFile(t, filepath.Join(target, "latin1.txt"), []byte("latin1\xe9 bastion-prod\n"))

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	if err := privacy.Run(t.Context(), s, privacy.Options{Paths: []string{target}, AsJSON: true}); err == nil {
		t.Fatalf("expected privacy findings, got clean output: %s", out.String())
	}
	text := out.String()
	for _, want := range []string{`\"ab\"`, "old@fmind.dev", "bastion-prod"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in findings:\n%s", want, text)
		}
	}
	for _, unwanted := range []string{"sub/go.sum", allowedEmail} {
		if strings.Contains(text, unwanted) {
			t.Fatalf("unexpected finding for %q:\n%s", unwanted, text)
		}
	}
}
