package claims_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/go-claims"

	"github.com/fmind/dot/dot/internal/report"
)

var modRepositories = claims.Module{
	Title:       "Repositories",
	Description: "Read-only status inspection and safe fast-forward-only repository pulling.",
}

func initTrackedClone(c *claims.C, root, home, name string) (clone, peer string) {
	c.Helper()
	bare := filepath.Join(root, name+".git")
	clone = filepath.Join(root, "ws", name)
	peer = filepath.Join(root, "peers", name)
	if err := os.MkdirAll(filepath.Dir(clone), 0o755); err != nil {
		c.Fatalf("mkdir clone parent: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(peer), 0o755); err != nil {
		c.Fatalf("mkdir peer parent: %v", err)
	}
	runGit(c, root, home, "init", "--bare", "-q", "-b", "main", bare)
	runGit(c, root, home, "clone", "-q", bare, clone)
	writeFile(c, filepath.Join(clone, "README.md"), "init\n")
	runGit(c, clone, home, "add", "README.md")
	runGit(c, clone, home, "commit", "-q", "-m", "init")
	runGit(c, clone, home, "push", "-q", "-u", "origin", "main")
	runGit(c, root, home, "clone", "-q", bare, peer)
	return clone, peer
}

func TestRepoStatusContracts(t *testing.T) {
	t.Parallel()

	modRepositories.Test(t, claims.Spec{
		ID:          "REPO-STATUS",
		Title:       "Status reports Git state and rejects non-repositories",
		Description: "`dot status` emits cached branch and cleanliness records for valid Git repositories and fails closed with exit 1 (`not_git_work_tree` and a recovery hint) on non-repository directories.",
		Tags:        []string{"cli", "git"},
		Requires:    []string{"ARCH-BOUNDARIES"},
	}, func(c *claims.C) {
		c.Rules(
			claims.Accept("reports cached branch state for valid repository", func() {
				home, env := newIsolatedHome(c)
				repoDir := filepath.Join(home, "demo")
				initGitRepo(c, repoDir, home)
				res := runDot(c, home, env, "status", "--json", repoDir)
				if res.ExitCode != 0 || res.Stderr != "" {
					c.Fatalf("status failed (%d): %s", res.ExitCode, res.Stderr)
				}
				var doc struct {
					Complete     bool `json:"complete"`
					Repositories []struct {
						Branch string `json:"branch"`
					} `json:"repositories"`
				}
				if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil || !doc.Complete || len(doc.Repositories) != 1 || doc.Repositories[0].Branch != "main" {
					c.Fatalf("unexpected status JSON: err=%v body=%q", err, res.Stdout)
				}
			}),
			claims.Reject("fails with not_git_work_tree outside Git repositories", func() {
				home, env := newIsolatedHome(c)
				res := runDot(c, home, env, "status", "--json", home)
				if res.ExitCode != 1 || res.Stdout != "" {
					c.Fatalf("expected exit 1, got (%q, %q, %d)", res.Stdout, res.Stderr, res.ExitCode)
				}
				var envDoc report.ErrorEnvelope
				if err := json.Unmarshal([]byte(res.Stderr), &envDoc); err != nil || envDoc.ErrorCode != "not_git_work_tree" {
					c.Fatalf("expected not_git_work_tree, got err=%v body=%q", err, res.Stderr)
				}
				txtRes := runDot(c, home, env, "status", home)
				if txtRes.ExitCode != 1 || !strings.Contains(txtRes.Stderr, "hint: Run inside a Git repository") {
					c.Fatalf("expected text hint, got (%q, %q, %d)", txtRes.Stdout, txtRes.Stderr, txtRes.ExitCode)
				}
			}),
		)
	})
}

func TestRepoPullContracts(t *testing.T) {
	t.Parallel()

	modRepositories.Test(t, claims.Spec{
		ID:          "REPO-PULL",
		Title:       "Pull fast-forwards safely and refuses dirty or diverged trees",
		Description: "`dot pull` leaves files untouched under `--dry-run`, fast-forwards clean behind clones from their upstream remote, skips dirty checkouts, and refuses diverged histories without merging or rebasing.",
		Tags:        []string{"cli", "git"},
		Requires:    []string{"REPO-STATUS"},
	}, func(c *claims.C) {
		c.Rules(
			claims.Accept("dry-run previews and pull fast-forwards a behind clone", func() {
				home, env := newIsolatedHome(c)
				clone, peer := initTrackedClone(c, home, home, "ff")
				commitFile(c, peer, home, "new.txt", "upstream\n", "upstream commit")
				runGit(c, peer, home, "push", "-q", "origin", "main")
				runGit(c, clone, home, "fetch", "-q", "origin")

				dryRes := runDot(c, home, env, "pull", "--dry-run", "--json", clone)
				if dryRes.ExitCode != 0 {
					c.Fatalf("pull --dry-run failed (%d): %s", dryRes.ExitCode, dryRes.Stderr)
				}
				if _, err := os.Stat(filepath.Join(clone, "new.txt")); !os.IsNotExist(err) {
					c.Fatalf("dry-run modified working tree: %v", err)
				}

				pullRes := runDot(c, home, env, "pull", "--json", clone)
				if pullRes.ExitCode != 0 {
					c.Fatalf("pull failed (%d): %s", pullRes.ExitCode, pullRes.Stderr)
				}
				if _, err := os.Stat(filepath.Join(clone, "new.txt")); err != nil {
					c.Fatalf("expected fast-forwarded file new.txt: %v", err)
				}
			}),
			claims.Reject("refuses diverged branches without merging or rebasing", func() {
				home, env := newIsolatedHome(c)
				clone, peer := initTrackedClone(c, home, home, "diverged")
				commitFile(c, peer, home, "remote.txt", "remote\n", "remote change")
				runGit(c, peer, home, "push", "-q", "origin", "main")
				commitFile(c, clone, home, "local.txt", "local\n", "local change")

				res := runDot(c, home, env, "pull", "--json", clone)
				if res.ExitCode != 1 || !strings.Contains(res.Stdout, "diverged from upstream") {
					c.Fatalf("expected diverged exit 1, got (%q, %q, %d)", res.Stdout, res.Stderr, res.ExitCode)
				}
				if _, err := os.Stat(filepath.Join(clone, "remote.txt")); !os.IsNotExist(err) {
					c.Fatalf("diverged pull must not merge remote.txt: %v", err)
				}
			}),
			claims.Accept("skips dirty working tree without overwriting edits", func() {
				home, env := newIsolatedHome(c)
				clone, peer := initTrackedClone(c, home, home, "dirty")
				commitFile(c, peer, home, "remote.txt", "remote\n", "remote change")
				runGit(c, peer, home, "push", "-q", "origin", "main")
				writeFile(c, filepath.Join(clone, "README.md"), "local-edit\n")

				res := runDot(c, home, env, "pull", "--json", clone)
				if res.ExitCode != 0 || !strings.Contains(res.Stdout, `"dirty"`) {
					c.Fatalf("expected dirty skip exit 0, got (%q, %q, %d)", res.Stdout, res.Stderr, res.ExitCode)
				}
				data, err := os.ReadFile(filepath.Join(clone, "README.md"))
				if err != nil || string(data) != "local-edit\n" {
					c.Fatalf("dirty file altered: %q (err=%v)", string(data), err)
				}
			}),
		)
	})
}
