package repo_test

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
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/repo"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func runGitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	cmd.Env = testkit.CleanGitEnv(dir, "")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v (dir=%s) failed: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func initTestRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, dir, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, dir, "add", "README.md")
	runGitCmd(t, dir, "commit", "-q", "-m", "init")
}

func initTrackedClone(t *testing.T, root, name string) (clone, peer string) {
	t.Helper()
	bare := filepath.Join(root, name+".git")
	clone = filepath.Join(root, "ws", name)
	peer = filepath.Join(root, "peers", name)
	if err := os.MkdirAll(filepath.Dir(clone), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(peer), 0o755); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, root, "init", "--bare", "-q", "-b", "main", bare)
	runGitCmd(t, root, "clone", "-q", bare, clone)
	if err := os.WriteFile(filepath.Join(clone, "README.md"), []byte("init\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, clone, "add", "README.md")
	runGitCmd(t, clone, "commit", "-q", "-m", "init")
	runGitCmd(t, clone, "push", "-q", "-u", "origin", "main")
	runGitCmd(t, root, "clone", "-q", bare, peer)
	return clone, peer
}

func commitFile(t *testing.T, dir, name, content, msg string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, dir, "add", name)
	runGitCmd(t, dir, "commit", "-q", "-m", msg)
}

func TestStatusAndPullContracts(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	r := filepath.Join(home, "fmind", "demo")
	initTestRepo(t, r)

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{Paths: []string{r}, AsJSON: true}); err != nil {
		t.Fatal(err)
	}
	var statusDoc struct {
		Complete       bool                `json:"complete"`
		NeedsAttention bool                `json:"needs_attention"`
		RemoteState    string              `json:"remote_state"`
		Repositories   []repo.StatusRecord `json:"repositories"`
	}
	if err := json.Unmarshal(out.Bytes(), &statusDoc); err != nil {
		t.Fatal(err)
	}
	if !statusDoc.Complete || !statusDoc.NeedsAttention || statusDoc.RemoteState != "cached" {
		t.Fatalf("unexpected status doc: %+v", statusDoc)
	}
	if len(statusDoc.Repositories) != 1 || statusDoc.Repositories[0].Branch != "main" {
		t.Fatalf("unexpected repos: %+v", statusDoc.Repositories)
	}

	out.Reset()
	if err := repo.RunPull(t.Context(), s, repo.PullOptions{Paths: []string{r}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "no upstream") {
		t.Fatalf("unexpected pull output: %s", out.String())
	}
}

func TestPullFastForwardQuietDirtyAndDiverged(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	ws := filepath.Join(home, "ws")

	// Clean up-to-date repo.
	clean, _ := initTrackedClone(t, home, "clean")

	// Repo behind upstream by 1 commit (fast-forward).
	behind, behindPeer := initTrackedClone(t, home, "behind")
	commitFile(t, behindPeer, "UP.md", "new\n", "upstream")
	runGitCmd(t, behindPeer, "push", "-q", "origin", "main")

	// Dirty repo skipped without modifying working tree.
	dirty, _ := initTrackedClone(t, home, "dirty")
	if err := os.WriteFile(filepath.Join(dirty, "LOCAL.txt"), []byte("wip\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Diverged repo reports error and ahead count.
	diverged, divPeer := initTrackedClone(t, home, "diverged")
	commitFile(t, diverged, "A.md", "local\n", "local")
	commitFile(t, divPeer, "B.md", "remote\n", "remote")
	runGitCmd(t, divPeer, "push", "-q", "origin", "main")

	cfgPath := filepath.Join(home, "dot.yaml")
	if err := os.WriteFile(cfgPath, []byte("pull:\n  directories:\n    - "+ws+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := app.New(cfgPath, true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	// Clean quiet pull is silent on stdout.
	if err := repo.RunPull(t.Context(), s, repo.PullOptions{Paths: []string{clean}, Quiet: true}); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatalf("expected silent stdout on clean quiet pull, got %q", out.String())
	}

	// Workspace scan exercises pullOne for clean, behind, dirty, and diverged.
	out.Reset()
	err := repo.RunPull(t.Context(), s, repo.PullOptions{})
	if err == nil || !strings.Contains(err.Error(), "diverged") && !strings.Contains(out.String(), "diverged") {
		t.Fatalf("expected runtime error for diverged repo, got %v", err)
	}
	for _, want := range []string{"clean", "behind", "dirty worktree", "diverged"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in pull output:\n%s", want, out.String())
		}
	}
	// Verify behind was actually fast-forwarded.
	if _, err := os.Stat(filepath.Join(behind, "UP.md")); err != nil {
		t.Fatalf("behind repo was not fast-forwarded: %v", err)
	}

	// Text table rendering after fast-forward shows clean repo and diverged error.
	out.Reset()
	_ = repo.RunPull(t.Context(), s, repo.PullOptions{Paths: []string{behind, diverged}})
	if !strings.Contains(out.String(), "REPO") || !strings.Contains(out.String(), "diverged") {
		t.Fatalf("unexpected pull table:\n%s", out.String())
	}

	// JSON pull output: empty workspace, quiet clean, and failure returning SilentExitError(1).
	emptyHome := t.TempDir()
	out.Reset()
	sEmpty := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	sEmpty.Home = emptyHome
	if err := repo.RunPull(t.Context(), sEmpty, repo.PullOptions{AsJSON: true}); err != nil {
		t.Fatalf("empty RunPull --json failed: %v", err)
	}
	var pullDoc struct {
		Passed       bool              `json:"passed"`
		Repositories []repo.PullResult `json:"repositories"`
	}
	if err := json.Unmarshal(out.Bytes(), &pullDoc); err != nil || !pullDoc.Passed || pullDoc.Repositories == nil || len(pullDoc.Repositories) != 0 {
		t.Fatalf("unexpected empty pull json: err=%v doc=%+v raw=%q", err, pullDoc, out.String())
	}

	out.Reset()
	if err := repo.RunPull(t.Context(), s, repo.PullOptions{Paths: []string{clean}, Quiet: true, AsJSON: true}); err != nil {
		t.Fatalf("quiet clean RunPull --json failed: %v", err)
	}
	if err := json.Unmarshal(out.Bytes(), &pullDoc); err != nil || !pullDoc.Passed || pullDoc.Repositories == nil || len(pullDoc.Repositories) != 0 {
		t.Fatalf("unexpected quiet clean pull json: err=%v doc=%+v raw=%q", err, pullDoc, out.String())
	}

	// Dry-run previews pending fast-forwards using cached refs without fetching or merging.
	dryBehind, dryPeer := initTrackedClone(t, home, "dry-behind")
	commitFile(t, dryPeer, "DRY.md", "new\n", "upstream")
	runGitCmd(t, dryPeer, "push", "-q", "origin", "main")
	runGitCmd(t, dryBehind, "fetch", "-q", "origin")
	out.Reset()
	if err := repo.RunPull(t.Context(), s, repo.PullOptions{Paths: []string{clean, dryBehind}, DryRun: true, Quiet: true, AsJSON: true}); err != nil {
		t.Fatalf("dry-run pull failed: %v", err)
	}
	if err := json.Unmarshal(out.Bytes(), &pullDoc); err != nil || !pullDoc.Passed || len(pullDoc.Repositories) != 1 || pullDoc.Repositories[0].Commits != 0 || !strings.Contains(pullDoc.Repositories[0].Skipped, "dry-run (would pull 1)") {
		t.Fatalf("unexpected dry-run pull json: err=%v doc=%+v raw=%q", err, pullDoc, out.String())
	}
	if _, err := os.Stat(filepath.Join(dryBehind, "DRY.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dry-run pull must not merge DRY.md: %v", err)
	}

	out.Reset()
	err = repo.RunPull(t.Context(), s, repo.PullOptions{Paths: []string{clean, diverged}, Quiet: true, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1) for diverged --json pull, got %v", err)
	}
	if err := json.Unmarshal(out.Bytes(), &pullDoc); err != nil || pullDoc.Passed || len(pullDoc.Repositories) != 1 || pullDoc.Repositories[0].Error == "" {
		t.Fatalf("unexpected diverged quiet pull json: err=%v doc=%+v raw=%q", err, pullDoc, out.String())
	}
}

func TestStatusFetchNeedsAttentionDetachedMergeAndGitdir(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	clean, _ := initTrackedClone(t, home, "clean")
	behind, behindPeer := initTrackedClone(t, home, "behind")
	commitFile(t, behindPeer, "UP.md", "new\n", "upstream")
	runGitCmd(t, behindPeer, "push", "-q", "origin", "main")

	// Detached HEAD repo.
	detached := filepath.Join(home, "detached")
	initTestRepo(t, detached)
	runGitCmd(t, detached, "checkout", "--detach", "-q", "HEAD")

	// Repo with MERGE_HEAD marker and .git pointer file.
	srcRepo := filepath.Join(home, "src-wt")
	initTestRepo(t, srcRepo)
	wt := filepath.Join(home, "linked-wt")
	runGitCmd(t, srcRepo, "worktree", "add", "-q", "-b", "feat", wt)
	wtGitDir := runGitCmd(t, wt, "rev-parse", "--absolute-git-dir")
	if err := os.WriteFile(filepath.Join(wtGitDir, "MERGE_HEAD"), []byte(strings.Repeat("a", 40)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	// Quiet filters out clean repo and is silent on clean text pass.
	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{
		Paths: []string{clean},
		Quiet: true,
	}); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatalf("expected silent stdout on clean quiet status, got %q", out.String())
	}

	// Quiet + AsJSON filters .repositories[] while keeping top-level needs_attention true.
	out.Reset()
	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{
		Paths:  []string{clean, detached},
		Quiet:  true,
		AsJSON: true,
	}); err != nil {
		t.Fatal(err)
	}
	var quietDoc struct {
		NeedsAttention bool                `json:"needs_attention"`
		Repositories   []repo.StatusRecord `json:"repositories"`
	}
	if err := json.Unmarshal(out.Bytes(), &quietDoc); err != nil {
		t.Fatal(err)
	}
	if !quietDoc.NeedsAttention || len(quietDoc.Repositories) != 1 || quietDoc.Repositories[0].Name != "detached" {
		t.Fatalf("unexpected quiet JSON status doc: %+v", quietDoc)
	}

	// --fetch refreshes behind count, detached reports short SHA, worktree reports merge op.
	out.Reset()
	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{
		Paths:  []string{clean, behind, detached, wt},
		Fetch:  true,
		AsJSON: true,
	}); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		RemoteState  string              `json:"remote_state"`
		Repositories []repo.StatusRecord `json:"repositories"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.RemoteState != "fetched" || len(doc.Repositories) != 4 {
		t.Fatalf("unexpected status doc: %+v", doc)
	}
	byName := make(map[string]repo.StatusRecord)
	for _, r := range doc.Repositories {
		byName[r.Name] = r
	}
	if byName["behind"].Behind != 1 || !byName["behind"].NeedsAttention {
		t.Fatalf("behind = %+v", byName["behind"])
	}
	if byName["detached"].Branch == "(detached)" || byName["detached"].Branch == "" {
		t.Fatalf("detached branch should be short SHA: %+v", byName["detached"])
	}
	if byName["linked-wt"].Operation != "merge" {
		t.Fatalf("linked-wt operation = %q, want merge", byName["linked-wt"].Operation)
	}

	// Text table includes NOTES column for repos with warnings/operations.
	out.Reset()
	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{Paths: []string{behind, wt}}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"REPO", "NOTES", "merge"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in status table:\n%s", want, out.String())
		}
	}

	// FindGitRepositories returns sorted unique paths.
	found, err := repo.FindGitRepositories(t.Context(), s, []string{behind, clean, behind})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 || !slices.IsSortedFunc(found, func(a, b string) int { return strings.Compare(filepath.Base(a), filepath.Base(b)) }) {
		t.Fatalf("unexpected sorted repos: %v", found)
	}
}

func TestGitRootAndStatusIgnoreInheritedGitDir(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(root, "foreign")
	initTestRepo(t, foreign)
	runGitCmd(t, foreign, "checkout", "-q", "-b", "foreign-branch")
	if err := os.WriteFile(filepath.Join(foreign, "dirty.txt"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(root, "target")
	initTestRepo(t, target)

	t.Setenv("GIT_DIR", filepath.Join(foreign, ".git"))
	t.Setenv("GIT_WORK_TREE", foreign)

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = root

	gotRoot, err := repo.GitRoot(t.Context(), s, target)
	if err != nil {
		t.Fatalf("GitRoot failed under inherited GIT_DIR: %v", err)
	}
	if gotRoot != target {
		t.Fatalf("GitRoot = %q, want %q", gotRoot, target)
	}

	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{
		Paths:  []string{target},
		AsJSON: true,
	}); err != nil {
		t.Fatalf("RunStatus failed under inherited GIT_DIR: %v", err)
	}
	var doc struct {
		Repositories []repo.StatusRecord `json:"repositories"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Repositories) != 1 || doc.Repositories[0].Branch != "main" || doc.Repositories[0].Dirty {
		t.Fatalf("unexpected status under inherited GIT_DIR: %+v", doc.Repositories)
	}
}

func TestRepoEdgeCasesNonGitUpstreamGoneAndEmptyWorkspace(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	// Non-git directory returns NotGitWorkTreeError.
	nonGit := filepath.Join(home, "plain")
	if err := os.MkdirAll(nonGit, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GitRoot(t.Context(), s, nonGit); err == nil {
		t.Fatalf("expected NotGitWorkTreeError for %s", nonGit)
	} else if _, ok := errors.AsType[*errs.NotGitWorkTreeError](err); !ok {
		t.Fatalf("expected NotGitWorkTreeError, got %v", err)
	}

	// Empty pull workspace emits clean empty messages for status and pull.
	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{}); err != nil {
		t.Fatalf("empty RunStatus failed: %v", err)
	}
	if !strings.Contains(out.String(), "No repositories found") {
		t.Fatalf("empty RunStatus output = %q", out.String())
	}
	out.Reset()
	if err := repo.RunPull(t.Context(), s, repo.PullOptions{}); err != nil {
		t.Fatalf("empty RunPull failed: %v", err)
	}
	if !strings.Contains(out.String(), "No git repositories found") {
		t.Fatalf("empty RunPull output = %q", out.String())
	}

	// Broken remote URL triggers fetch failure with credential redaction and Complete=false.
	broken, _ := initTrackedClone(t, home, "broken")
	runGitCmd(t, broken, "remote", "set-url", "origin", "file:///nonexistent-dot-test-bare-repo")
	out.Reset()
	err := repo.RunStatus(t.Context(), s, repo.StatusOptions{Paths: []string{broken}, Fetch: true, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1) on unreachable fetch remote with --json, got %v", err)
	}
	var doc struct {
		Complete     bool                `json:"complete"`
		Repositories []repo.StatusRecord `json:"repositories"`
	}
	if uerr := json.Unmarshal(out.Bytes(), &doc); uerr != nil {
		t.Fatal(uerr)
	}
	if doc.Complete || len(doc.Repositories) != 1 || doc.Repositories[0].Error == "" {
		t.Fatalf("expected Complete=false with repo error, got %+v", doc)
	}

	// Upstream gone: delete remote branch and fetch --prune so status reports "upstream gone" and pull skips.
	gone, gonePeer := initTrackedClone(t, home, "gone")
	runGitCmd(t, gone, "checkout", "-q", "-b", "temp-branch")
	runGitCmd(t, gone, "push", "-q", "-u", "origin", "temp-branch")
	runGitCmd(t, gonePeer, "push", "-q", "origin", "--delete", "temp-branch")
	runGitCmd(t, gone, "fetch", "-q", "--prune")

	out.Reset()
	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{Paths: []string{gone}, AsJSON: true}); err != nil {
		t.Fatalf("RunStatus upstream gone failed: %v", err)
	}
	var goneDoc struct {
		Repositories []repo.StatusRecord `json:"repositories"`
	}
	if err := json.Unmarshal(out.Bytes(), &goneDoc); err != nil {
		t.Fatal(err)
	}
	if len(goneDoc.Repositories) != 1 || !goneDoc.Repositories[0].UpstreamGone || goneDoc.Repositories[0].Operation != "" {
		t.Fatalf("expected upstream_gone=true and empty operation, got %+v", goneDoc.Repositories)
	}
	out.Reset()
	if err := repo.RunPull(t.Context(), s, repo.PullOptions{Paths: []string{gone}}); err != nil {
		t.Fatalf("RunPull upstream gone failed: %v", err)
	}
	if !strings.Contains(out.String(), "upstream gone") {
		t.Fatalf("expected upstream gone skip in pull output:\n%s", out.String())
	}
}

func TestRepoRelativeGitDirBrokenRemoteAndDiscovery(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	// Repo with relative gitdir: pointer.
	relRepo := filepath.Join(home, "rel-repo")
	initTestRepo(t, relRepo)
	realGit := filepath.Join(home, "real.git")
	if err := os.Rename(filepath.Join(relRepo, ".git"), realGit); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(relRepo, ".git"), []byte("gitdir: ../real.git\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Repo with broken remote for pullOne fetch error and text RunStatus --fetch.
	broken, _ := initTrackedClone(t, home, "broken")
	runGitCmd(t, broken, "remote", "set-url", "origin", "file:///nonexistent-dot-test-bare-repo")

	// Dirty and ahead-only repos exercise statusRow/statusCellStyle branches.
	dirty, _ := initTrackedClone(t, home, "dirty")
	if err := os.WriteFile(filepath.Join(dirty, "WIP.txt"), []byte("wip\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ahead, _ := initTrackedClone(t, home, "ahead")
	commitFile(t, ahead, "A.md", "local\n", "ahead")

	// Workspace directory with non-git file and child directory alongside a direct repo root.
	ws := filepath.Join(home, "mixed-ws")
	if err := os.MkdirAll(filepath.Join(ws, "plain-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "notes.txt"), []byte("ignore\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wsRepo := filepath.Join(ws, "actual-repo")
	initTestRepo(t, wsRepo)

	cfgPath := filepath.Join(home, "dot.yaml")
	cfgBody := "pull:\n  directories:\n    - " + relRepo + "\n    - " + ws + "\n"
	if err := os.WriteFile(cfgPath, []byte(cfgBody), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := app.New(cfgPath, true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	found, err := repo.FindGitRepositories(t.Context(), s, nil)
	if err != nil {
		t.Fatalf("FindGitRepositories failed: %v", err)
	}
	if len(found) != 2 {
		t.Fatalf("expected 2 discovered repos (rel-repo + actual-repo), got %v", found)
	}

	// Relative gitdir resolves cleanly.
	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{Paths: []string{relRepo}, AsJSON: true}); err != nil {
		t.Fatalf("RunStatus on relative gitdir failed: %v", err)
	}

	// RunPull records fetch error on broken remote.
	out.Reset()
	if err := repo.RunPull(t.Context(), s, repo.PullOptions{Paths: []string{broken}, AsJSON: true}); err == nil {
		t.Fatal("expected error pulling broken remote")
	}
	if !strings.Contains(out.String(), `"error":`) {
		t.Fatalf("expected error field in pull json:\n%s", out.String())
	}

	// Text RunStatus --fetch returns incomplete error and renders error, dirty, and ahead cells.
	out.Reset()
	err = repo.RunStatus(t.Context(), s, repo.StatusOptions{Paths: []string{broken, dirty, ahead}, Fetch: true})
	if err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("expected incomplete error, got %v", err)
	}
	for _, want := range []string{"REPO", "error", "dirty"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in status table:\n%s", want, out.String())
		}
	}
}

func TestRepoPullStatusAndDiscoveryEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("fake_runner_protocol_and_cancellation_edges", func(t *testing.T) {
		t.Parallel()
		home := t.TempDir()
		r := filepath.Join(home, "r")
		if err := os.MkdirAll(r, 0o755); err != nil {
			t.Fatal(err)
		}
		// Write invalid (non-gitdir:) .git file so resolveGitDir falls back to rev-parse.
		if err := os.WriteFile(filepath.Join(r, ".git"), []byte("invalid pointer\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		newState := func(fn func([]string, runner.RunOptions) (runner.CommandResult, error)) (*app.State, *bytes.Buffer) {
			var out bytes.Buffer
			s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
			s.Home = home
			s.Runner = &testkit.FakeRunner{
				WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "git" },
				RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
					if strings.Contains(strings.Join(args, " "), "rev-parse --show-toplevel") {
						return runner.CommandResult{Stdout: r + "\n"}, nil
					}
					return fn(args, opts)
				},
			}
			return s, &out
		}

		// applyPullStep: merge failure, post-fetch dirty, post-fetch no upstream.
		for name, tc := range map[string]struct {
			fn   func(calls *int, args []string) (runner.CommandResult, error)
			want string
		}{
			"merge_fail": {
				fn: func(_ *int, args []string) (runner.CommandResult, error) {
					joined := strings.Join(args, " ")
					switch {
					case strings.Contains(joined, "status"):
						return runner.CommandResult{Stdout: "# branch.head main\n# branch.upstream origin/main\n# branch.ab +0 -2\n"}, nil
					case strings.Contains(joined, "merge"):
						return runner.CommandResult{ReturnCode: 128, Stderr: "ff failed"}, nil
					default:
						return runner.CommandResult{}, nil
					}
				},
				want: "ff failed",
			},
			"post_fetch_dirty": {
				fn: func(calls *int, args []string) (runner.CommandResult, error) {
					if strings.Contains(strings.Join(args, " "), "status") {
						*calls++
						if *calls == 1 {
							return runner.CommandResult{Stdout: "# branch.head main\n# branch.upstream origin/main\n# branch.ab +0 -0\n"}, nil
						}
						return runner.CommandResult{Stdout: "# branch.head main\n# branch.upstream origin/main\n# branch.ab +0 -0\n? dirty.txt\n"}, nil
					}
					return runner.CommandResult{}, nil
				},
				want: "dirty worktree",
			},
			"post_fetch_no_upstream": {
				fn: func(calls *int, args []string) (runner.CommandResult, error) {
					if strings.Contains(strings.Join(args, " "), "status") {
						*calls++
						if *calls == 1 {
							return runner.CommandResult{Stdout: "# branch.head main\n# branch.upstream origin/main\n# branch.ab +0 -0\n"}, nil
						}
						return runner.CommandResult{Stdout: "# branch.head main\n"}, nil
					}
					return runner.CommandResult{}, nil
				},
				want: `"no_upstream":true`,
			},
		} {
			t.Run("pull_"+name, func(t *testing.T) {
				t.Parallel()
				calls := 0
				s, out := newState(func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
					return tc.fn(&calls, args)
				})
				_ = repo.RunPull(t.Context(), s, repo.PullOptions{Paths: []string{r}, AsJSON: true})
				if !strings.Contains(out.String(), tc.want) {
					t.Fatalf("pull %s: missing %q in %s", name, tc.want, out.String())
				}
			})
		}

		// readBranchStatus and resolveGitDir edges.
		for name, tc := range map[string]struct {
			fn   func(args []string) (runner.CommandResult, error)
			want string
		}{
			"detached_initial_oid_and_empty_gitdir": {
				fn: func(args []string) (runner.CommandResult, error) {
					joined := strings.Join(args, " ")
					switch {
					case strings.Contains(joined, "status"):
						return runner.CommandResult{Stdout: "# branch.oid (initial)\n# branch.head (detached)\n"}, nil
					case strings.Contains(joined, "rev-parse --short"):
						return runner.CommandResult{Stdout: "abc1234\n"}, nil
					case strings.Contains(joined, "rev-parse --absolute-git-dir"):
						return runner.CommandResult{Stdout: ""}, nil
					default:
						return runner.CommandResult{}, nil
					}
				},
				want: "empty metadata directory",
			},
			"detached_initial_oid_valid_gitdir": {
				fn: func(args []string) (runner.CommandResult, error) {
					joined := strings.Join(args, " ")
					switch {
					case strings.Contains(joined, "status"):
						return runner.CommandResult{Stdout: "# branch.oid (initial)\n# branch.head (detached)\n"}, nil
					case strings.Contains(joined, "rev-parse --short"):
						return runner.CommandResult{Stdout: "abc1234\n"}, nil
					case strings.Contains(joined, "rev-parse --absolute-git-dir"):
						return runner.CommandResult{Stdout: r + "/.gitdir\n"}, nil
					default:
						return runner.CommandResult{}, nil
					}
				},
				want: `"branch":"abc1234"`,
			},
			"missing_branch_head": {
				fn: func(args []string) (runner.CommandResult, error) {
					if strings.Contains(strings.Join(args, " "), "status") {
						return runner.CommandResult{Stdout: "# branch.oid abcdef1\n"}, nil
					}
					return runner.CommandResult{}, nil
				},
				want: "failed to parse branch status",
			},
			"malformed_upstream_counts": {
				fn: func(args []string) (runner.CommandResult, error) {
					if strings.Contains(strings.Join(args, " "), "status") {
						return runner.CommandResult{Stdout: "# branch.head main\n# branch.ab +x -y\n"}, nil
					}
					return runner.CommandResult{}, nil
				},
				want: "failed to parse upstream count",
			},
		} {
			t.Run("status_"+name, func(t *testing.T) {
				t.Parallel()
				s, out := newState(func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
					return tc.fn(args)
				})
				_ = repo.RunStatus(t.Context(), s, repo.StatusOptions{Paths: []string{r}, AsJSON: true})
				if !strings.Contains(out.String(), tc.want) {
					t.Fatalf("status %s: missing %q in %s", name, tc.want, out.String())
				}
			})
		}

		// Canceled context propagates from GitRoot, RunStatus, and RunPull.
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		sCancel := app.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
		sCancel.Home = home
		sCancel.Runner = &testkit.FakeRunner{
			WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "git" },
			RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return runner.CommandResult{}, context.Canceled
			},
		}
		if _, err := repo.GitRoot(ctx, sCancel, r); !errors.Is(err, context.Canceled) {
			t.Fatalf("GitRoot expected context.Canceled, got %v", err)
		}
		if err := repo.RunStatus(ctx, sCancel, repo.StatusOptions{Paths: []string{r}}); !errors.Is(err, context.Canceled) {
			t.Fatalf("RunStatus expected context.Canceled, got %v", err)
		}
		if err := repo.RunPull(ctx, sCancel, repo.PullOptions{Paths: []string{r}}); !errors.Is(err, context.Canceled) {
			t.Fatalf("RunPull expected context.Canceled, got %v", err)
		}
	})
}

func TestFindGitRepositoriesValidatesExplicitConfig(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	r := filepath.Join(home, "repo")
	initTestRepo(t, r)
	missingCfg := filepath.Join(home, "missing.yaml")

	// Without explicit flag, explicit paths ignore dot.yaml even if ConfigArg points at a missing file.
	sImplicit := app.New(missingCfg, true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	sImplicit.Home = home
	if _, err := repo.FindGitRepositories(t.Context(), sImplicit, []string{r}); err != nil {
		t.Fatalf("expected implicit explicit-path lookup to ignore dot.yaml, got %v", err)
	}

	// With ConfigExplicit, missing --config fails closed even on explicit paths.
	sExplicit := app.New(missingCfg, true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	sExplicit.Home = home
	sExplicit.ConfigExplicit = true
	if _, err := repo.FindGitRepositories(t.Context(), sExplicit, []string{r}); err == nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected wrapped os.ErrNotExist for explicit --config, got %v", err)
	}
}

func TestStatusStashesAndTimeouts(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	clean, _ := initTrackedClone(t, home, "clean")
	stashed, _ := initTrackedClone(t, home, "stashed")

	// Add 1 stash and verify JSON, quiet filtering, and singular note.
	if err := os.WriteFile(filepath.Join(stashed, "README.md"), []byte("stash-1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, stashed, "stash", "push", "-q", "-m", "one")

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{Paths: []string{clean, stashed}, Quiet: true, AsJSON: true}); err != nil {
		t.Fatalf("RunStatus stash 1 json failed: %v", err)
	}
	if !strings.Contains(out.String(), `"stashes":1`) {
		t.Fatalf("expected stashes:1 in JSON, got %s", out.String())
	}
	var doc struct {
		NeedsAttention bool                `json:"needs_attention"`
		Repositories   []repo.StatusRecord `json:"repositories"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if !doc.NeedsAttention || len(doc.Repositories) != 1 || doc.Repositories[0].Name != "stashed" || doc.Repositories[0].Stashes != 1 {
		t.Fatalf("unexpected stash 1 doc: %+v", doc)
	}

	out.Reset()
	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{Paths: []string{clean}, AsJSON: true}); err != nil {
		t.Fatalf("RunStatus clean json failed: %v", err)
	}
	if strings.Contains(out.String(), `"stashes"`) {
		t.Fatalf("expected stashes omitted when 0, got %s", out.String())
	}

	out.Reset()
	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{Paths: []string{stashed}}); err != nil {
		t.Fatalf("RunStatus stash 1 text failed: %v", err)
	}
	if !strings.Contains(out.String(), "NOTES") || !strings.Contains(out.String(), "1 stash") {
		t.Fatalf("expected '1 stash' in NOTES table:\n%s", out.String())
	}

	// Add a second stash and verify plural note.
	if err := os.WriteFile(filepath.Join(stashed, "README.md"), []byte("stash-2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, stashed, "stash", "push", "-q", "-m", "two")

	out.Reset()
	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{Paths: []string{stashed}, AsJSON: true}); err != nil {
		t.Fatalf("RunStatus stash 2 json failed: %v", err)
	}
	if !strings.Contains(out.String(), `"stashes":2`) {
		t.Fatalf("expected stashes:2 in JSON, got %s", out.String())
	}
	out.Reset()
	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{Paths: []string{stashed}}); err != nil {
		t.Fatalf("RunStatus stash 2 text failed: %v", err)
	}
	if !strings.Contains(out.String(), "2 stashes") {
		t.Fatalf("expected '2 stashes' in NOTES table:\n%s", out.String())
	}

	// Malformed stash header fails cleanly.
	r := filepath.Join(home, "bad-stash")
	if err := os.MkdirAll(r, 0o755); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	sBad := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	sBad.Home = home
	sBad.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "git" },
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			joined := strings.Join(args, " ")
			if strings.Contains(joined, "rev-parse --show-toplevel") {
				return runner.CommandResult{Stdout: r + "\n"}, nil
			}
			return runner.CommandResult{Stdout: "# branch.head main\n# stash bad\n"}, nil
		},
	}
	_ = repo.RunStatus(t.Context(), sBad, repo.StatusOptions{Paths: []string{r}, AsJSON: true})
	if !strings.Contains(out.String(), "failed to parse stash count") {
		t.Fatalf("expected stash parse error, got %s", out.String())
	}

	// Custom s.Timeout propagates to GitRoot, RunStatus --fetch, and RunPull.
	var timeouts []time.Duration
	sTO := app.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	sTO.Home = home
	sTO.Timeout = 5 * time.Second
	sTO.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "git" },
		RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
			timeouts = append(timeouts, opts.Timeout)
			joined := strings.Join(args, " ")
			switch {
			case strings.Contains(joined, "rev-parse --show-toplevel"):
				return runner.CommandResult{Stdout: r + "\n"}, nil
			case strings.Contains(joined, "rev-parse --absolute-git-dir"):
				return runner.CommandResult{Stdout: r + "/.git\n"}, nil
			case strings.Contains(joined, "status"):
				return runner.CommandResult{Stdout: "# branch.head main\n# branch.upstream origin/main\n# branch.ab +0 -0\n"}, nil
			default:
				return runner.CommandResult{}, nil
			}
		},
	}
	if _, err := repo.GitRoot(t.Context(), sTO, r); err != nil {
		t.Fatalf("GitRoot failed: %v", err)
	}
	if err := repo.RunStatus(t.Context(), sTO, repo.StatusOptions{Paths: []string{r}, Fetch: true}); err != nil {
		t.Fatalf("RunStatus --fetch failed: %v", err)
	}
	if err := repo.RunPull(t.Context(), sTO, repo.PullOptions{Paths: []string{r}}); err != nil {
		t.Fatalf("RunPull failed: %v", err)
	}
	if len(timeouts) == 0 {
		t.Fatal("expected recorded timeouts")
	}
	for _, d := range timeouts {
		if d <= 0 || d > 5*time.Second {
			t.Fatalf("timeout %v exceeded custom 5s limit", d)
		}
	}
}

func TestDiscoverReposGlobAndSymlinkDir(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "dot.yaml"), []byte("pull:\n  directories:\n    - ~/customers/*\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	realRepo := filepath.Join(home, "real-repo")
	if err := os.MkdirAll(filepath.Join(realRepo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	custA := filepath.Join(home, "customers", "alpha")
	if err := os.MkdirAll(filepath.Join(custA, "svc", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realRepo, filepath.Join(custA, "linked")); err != nil {
		t.Fatal(err)
	}
	s := app.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	s.Home = home
	got, err := repo.FindGitRepositories(t.Context(), s, nil)
	if err != nil {
		t.Fatalf("FindGitRepositories glob failed: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 repos (regular + symlinked), got %v", got)
	}
}
