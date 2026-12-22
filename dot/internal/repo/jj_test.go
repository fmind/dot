package repo_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/repo"
	"github.com/fmind/dot/dot/internal/state"
)

func requireJJ(t *testing.T) string {
	t.Helper()
	bin, err := exec.LookPath("jj")
	if err != nil {
		t.Skip("jj binary not available")
	}
	return bin
}

func runJJCmd(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmdArgs := make([]string, 0, 6+len(args))
	cmdArgs = append(cmdArgs,
		"--no-pager",
		"--color=never",
		"--config", "user.name=Test",
		"--config", "user.email=test@example.com",
	)
	cmdArgs = append(cmdArgs, args...)
	cmd := exec.CommandContext(t.Context(), requireJJ(t), cmdArgs...)
	cmd.Dir = dir
	env := append(cleanGitEnv(), "JJ_CONFIG=/dev/null")
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("jj %v (dir=%s) failed: %v\n%s", args, dir, err, out)
	}
}

func initColocatedClone(t *testing.T, root, name string, track bool) (clone, peer string) {
	t.Helper()
	clone, peer = initTrackedClone(t, root, name)
	runJJCmd(t, clone, "git", "init")
	if track {
		runJJCmd(t, clone, "bookmark", "track", "main@origin")
	}
	return clone, peer
}

func readStatusDoc(t *testing.T, out []byte) struct {
	Complete       bool                `json:"complete"`
	NeedsAttention bool                `json:"needs_attention"`
	RemoteState    string              `json:"remote_state"`
	Repositories   []repo.StatusRecord `json:"repositories"`
} {
	t.Helper()
	var doc struct {
		Complete       bool                `json:"complete"`
		NeedsAttention bool                `json:"needs_attention"`
		RemoteState    string              `json:"remote_state"`
		Repositories   []repo.StatusRecord `json:"repositories"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("unmarshal status JSON: %v\n%s", err, out)
	}
	return doc
}

func TestJJStatusCleanAheadDirtyAndNoUpstream(t *testing.T) {
	requireJJ(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("JJ_CONFIG", "/dev/null")

	clean, _ := initColocatedClone(t, home, "jj-clean", true)

	ahead, _ := initColocatedClone(t, home, "jj-ahead", true)
	if err := os.WriteFile(filepath.Join(ahead, "LOCAL.md"), []byte("local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runJJCmd(t, ahead, "commit", "-m", "feat: local")

	dirty, _ := initColocatedClone(t, home, "jj-dirty", true)
	if err := os.WriteFile(filepath.Join(dirty, "EDIT.txt"), []byte("wip\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	localOnly := filepath.Join(home, "fmind", "jj-local")
	initTestRepo(t, localOnly)
	runJJCmd(t, localOnly, "git", "init")

	var out bytes.Buffer
	s := state.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	// Quiet status hides clean, in-sync colocated jj repo.
	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{
		Paths:          []string{clean},
		NeedsAttention: true,
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "All 1 repositories are clean and in sync.") {
		t.Fatalf("expected clean jj summary, got %q", out.String())
	}

	out.Reset()
	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{
		Paths:  []string{clean, ahead, dirty, localOnly},
		AsJSON: true,
	}); err != nil {
		t.Fatal(err)
	}
	doc := readStatusDoc(t, out.Bytes())
	byName := make(map[string]repo.StatusRecord)
	for _, r := range doc.Repositories {
		byName[r.Name] = r
	}

	c := byName["jj-clean"]
	if c.Branch != "main" || c.Upstream != "origin/main" || c.Dirty || c.Ahead != 0 || c.Behind != 0 || c.Operation != "" || c.NeedsAttention {
		t.Fatalf("jj-clean = %+v", c)
	}

	a := byName["jj-ahead"]
	if a.Dirty || a.Ahead != 1 || a.Behind != 0 || a.Upstream != "origin/main" || !a.NeedsAttention {
		t.Fatalf("jj-ahead = %+v", a)
	}

	d := byName["jj-dirty"]
	if !d.Dirty || !d.NeedsAttention {
		t.Fatalf("jj-dirty = %+v", d)
	}

	l := byName["jj-local"]
	if l.Upstream != "" || !l.NeedsAttention {
		t.Fatalf("jj-local = %+v", l)
	}
}

func TestJJPullFastForwardTrackedAndUntracked(t *testing.T) {
	requireJJ(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("JJ_CONFIG", "/dev/null")

	tracked, trackedPeer := initColocatedClone(t, home, "jj-tracked", true)
	commitFile(t, trackedPeer, "UP.md", "upstream\n", "upstream")
	runGitCmd(t, trackedPeer, "push", "-q", "origin", "main")

	untracked, untrackedPeer := initColocatedClone(t, home, "jj-untracked", false)
	commitFile(t, untrackedPeer, "UP2.md", "upstream2\n", "upstream2")
	runGitCmd(t, untrackedPeer, "push", "-q", "origin", "main")

	var out bytes.Buffer
	s := state.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	// Status --fetch detects behind=1 on both repos without mutating working copy.
	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{
		Paths:  []string{tracked, untracked},
		Fetch:  true,
		AsJSON: true,
	}); err != nil {
		t.Fatal(err)
	}
	sdoc := readStatusDoc(t, out.Bytes())
	for _, r := range sdoc.Repositories {
		if r.Behind != 1 || r.Ahead != 0 || !r.NeedsAttention {
			t.Fatalf("status --fetch %s = %+v", r.Name, r)
		}
	}
	if _, err := os.Stat(filepath.Join(tracked, "UP.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("status --fetch should not update working copy")
	}

	// Pull advances both tracked and untracked colocated repos.
	out.Reset()
	if err := repo.RunPull(t.Context(), s, repo.PullOptions{
		Paths: []string{tracked, untracked},
	}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		filepath.Join(tracked, "UP.md"),
		filepath.Join(untracked, "UP2.md"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected pulled file %s: %v", p, err)
		}
	}

	// Subsequent status reports both clean and in sync.
	out.Reset()
	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{
		Paths:  []string{tracked, untracked},
		AsJSON: true,
	}); err != nil {
		t.Fatal(err)
	}
	after := readStatusDoc(t, out.Bytes())
	for _, r := range after.Repositories {
		if r.NeedsAttention || r.Ahead != 0 || r.Behind != 0 || r.Dirty {
			t.Fatalf("after pull %s = %+v", r.Name, r)
		}
	}
}

func TestJJPullGuardsDirtyDescribedDivergedAndConflict(t *testing.T) {
	requireJJ(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("JJ_CONFIG", "/dev/null")

	// Dirty working copy skipped.
	dirty, dirtyPeer := initColocatedClone(t, home, "jj-pull-dirty", true)
	commitFile(t, dirtyPeer, "UP.md", "up\n", "up")
	runGitCmd(t, dirtyPeer, "push", "-q", "origin", "main")
	if err := os.WriteFile(filepath.Join(dirty, "WIP.txt"), []byte("wip\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Empty described placeholder @ skipped so description is never abandoned.
	described, descPeer := initColocatedClone(t, home, "jj-pull-desc", true)
	commitFile(t, descPeer, "UP.md", "up\n", "up")
	runGitCmd(t, descPeer, "push", "-q", "origin", "main")
	runJJCmd(t, described, "describe", "-m", "wip: placeholder")

	// Diverged repo reports error and ahead count.
	diverged, divPeer := initColocatedClone(t, home, "jj-pull-div", true)
	if err := os.WriteFile(filepath.Join(diverged, "A.md"), []byte("local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runJJCmd(t, diverged, "commit", "-m", "feat: local")
	commitFile(t, divPeer, "B.md", "remote\n", "remote")
	runGitCmd(t, divPeer, "push", "-q", "origin", "main")

	// Conflicted repo surfaces conflict in status and fails pull closed.
	conflicted, confPeer := initColocatedClone(t, home, "jj-pull-conflict", true)
	if err := os.WriteFile(filepath.Join(conflicted, "README.md"), []byte("local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runJJCmd(t, conflicted, "commit", "-m", "feat: local readme")
	commitFile(t, confPeer, "README.md", "remote\n", "remote readme")
	runGitCmd(t, confPeer, "push", "-q", "origin", "main")
	runJJCmd(t, conflicted, "git", "fetch")
	runJJCmd(t, conflicted, "rebase", "-r", "@-", "-d", "main@origin")

	var out bytes.Buffer
	s := state.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	if err := repo.RunStatus(t.Context(), s, repo.StatusOptions{
		Paths:  []string{conflicted},
		AsJSON: true,
	}); err != nil {
		t.Fatal(err)
	}
	sdoc := readStatusDoc(t, out.Bytes())
	if sdoc.Repositories[0].Operation != "conflict" || !sdoc.Repositories[0].NeedsAttention {
		t.Fatalf("conflicted status = %+v", sdoc.Repositories[0])
	}

	out.Reset()
	err := repo.RunPull(t.Context(), s, repo.PullOptions{
		Paths: []string{dirty, described, diverged, conflicted},
	})
	if errs.CodeOf(err) != errs.CodeRuntime {
		t.Fatalf("expected runtime error, got %v", err)
	}
	gotOut := out.String()
	for _, want := range []string{"dirty worktree", "working copy has description", "diverged", "conflict"} {
		if !strings.Contains(gotOut, want) {
			t.Fatalf("missing %q in jj pull output:\n%s", want, gotOut)
		}
	}
}
