package repoops_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/repoops"
)

func TestFindRepoRoot(t *testing.T) {
	t.Parallel()
	root, err := repoops.FindRepoRoot()
	if err != nil {
		t.Fatalf("FindRepoRoot: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "mise.toml")); err != nil {
		t.Fatalf("expected mise.toml at %s: %v", root, err)
	}
}

func TestGuideHelpersAndDiscovery(t *testing.T) {
	t.Parallel()
	if repoops.HasBadGuideMarkers("plain text") {
		t.Fatal("plain text should not have bad markers")
	}
	if !repoops.HasBadGuideMarkers(repoops.GuideEndMarker + "\n" + repoops.GuideStartMarker) {
		t.Fatal("inverted markers must be rejected")
	}
	dir := t.TempDir()
	refs := filepath.Join(dir, "references")
	if err := os.MkdirAll(filepath.Join(refs, "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	alpha := filepath.Join(refs, "alpha.md")
	beta := filepath.Join(refs, "beta.md")
	for p, body := range map[string]string{
		alpha:                                 "---\nname: alpha\ndescription: Alpha guide.\n---\n",
		beta:                                  "---\nname: beta\ndescription: Beta guide.\n---\n",
		filepath.Join(refs, "notes.md"):       "# Supporting note\n",
		filepath.Join(refs, "templates/a.md"): "---\nname: tmpl\ndescription: Ignored.\n---\n",
	} {
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := repoops.ListSkillGuides(dir)
	if err != nil {
		t.Fatalf("ListSkillGuides: %v", err)
	}
	if diff := cmp.Diff([]string{alpha, beta}, got); diff != "" {
		t.Fatalf("ListSkillGuides mismatch (-want +got):\n%s", diff)
	}
	block := repoops.RenderGuideIndex(dir, []repoops.GuideEntry{
		{Path: alpha, Name: "alpha", Description: "Alpha guide."},
		{Path: beta, Name: "beta", Description: "Beta guide."},
	})
	doc := "# Skill\n\n" + repoops.GuideStartMarker + "\nold\n" + repoops.GuideEndMarker + "\n"
	updated, changed := repoops.ReplaceGuideBlock(doc, block)
	if !changed || !strings.Contains(updated, "- [alpha](references/alpha.md): Alpha guide.") || !strings.Contains(updated, "- [beta](references/beta.md): Beta guide.") {
		t.Fatalf("unexpected ReplaceGuideBlock output (changed=%v):\n%s", changed, updated)
	}
}

func TestCopyRegularDirAndIsolatedEnv(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	dst := filepath.Join(tmp, "dst")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "sub", "f.txt"), []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := repoops.CopyRegularDir(src, dst); err != nil {
		t.Fatalf("CopyRegularDir: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dst, "sub", "f.txt")); err != nil || string(got) != "hi" {
		t.Fatalf("copied file = (%q, %v), want (hi, nil)", got, err)
	}
	if err := os.Symlink(filepath.Join(src, "sub", "f.txt"), filepath.Join(src, "link")); err != nil {
		t.Fatal(err)
	}
	if err := repoops.CopyRegularDir(src, filepath.Join(tmp, "dst2")); err == nil {
		t.Fatal("expected symlink rejection")
	}

	env := repoops.IsolatedGlobalMiseEnv("/ws", "/ws/.config/mise", "/repo", "1")
	if env["MISE_LOCKED"] != "1" || !strings.Contains(env["MISE_TRUSTED_CONFIG_PATHS"], "/repo") {
		t.Fatalf("unexpected IsolatedGlobalMiseEnv: %v", env)
	}
}
