package repo_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/repo"
	"github.com/fmind/dot/dot/internal/testkit"
)

func runGitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	cmd.Env = testkit.CleanGitEnv(os.Getenv("HOME"), "")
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
	home := t.TempDir()
	t.Setenv("HOME", home)
	r := filepath.Join(home, "fmind", "demo")
	initTestRepo(t, r)

	var out bytes.Buffer
	s := cli.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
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
	home := t.TempDir()
	t.Setenv("HOME", home)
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
	s := cli.New(cfgPath, true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	// Clean quiet pull prints summary.
	if err := repo.RunPull(t.Context(), s, repo.PullOptions{Paths: []string{clean}, Quiet: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "All 1 repositories are up to date.") {
		t.Fatalf("expected up-to-date summary, got %q", out.String())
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
	sEmpty := cli.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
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
	home := t.TempDir()
	t.Setenv("HOME", home)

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
	s := cli.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	// Quiet filters out clean repo.
	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{
		Paths: []string{clean},
		Quiet: true,
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "All 1 repositories are clean and in sync.") {
		t.Fatalf("expected clean summary, got %q", out.String())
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
	s := cli.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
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
	home := t.TempDir()
	t.Setenv("HOME", home)

	var out bytes.Buffer
	s := cli.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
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
	if len(goneDoc.Repositories) != 1 || goneDoc.Repositories[0].Operation != "upstream gone" {
		t.Fatalf("expected upstream gone operation, got %+v", goneDoc.Repositories)
	}
	out.Reset()
	if err := repo.RunPull(t.Context(), s, repo.PullOptions{Paths: []string{gone}}); err != nil {
		t.Fatalf("RunPull upstream gone failed: %v", err)
	}
	if !strings.Contains(out.String(), "upstream gone") {
		t.Fatalf("expected upstream gone skip in pull output:\n%s", out.String())
	}
}
