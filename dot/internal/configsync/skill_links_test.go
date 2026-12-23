package configsync_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/configsync"
)

func setupSkillFixture(t *testing.T) (source, home string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	source = filepath.Join(root, "source")
	home = filepath.Join(root, "home")
	if err := os.MkdirAll(filepath.Join(source, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(source, "skills", "python")
	if err := os.MkdirAll(pkg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "SKILL.md"), []byte("# Fixture\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return source, home
}

func runSync(t *testing.T, source, home string, write bool) ([]configsync.Result, error) {
	t.Helper()
	return configsync.SyncConfigs(t.Context(), configsync.ConfigsOptions{Source: source, Home: home, Write: write})
}

func TestRetiredRepositoryLinksPrunedWhenOwnedBySource(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		rename bool
	}{
		{"delete", false},
		{"rename", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			source, home := setupSkillFixture(t)
			if _, err := runSync(t, source, home, true); err != nil {
				t.Fatal(err)
			}
			catalog := filepath.Join(home, ".agents", "skills")
			peer := filepath.Join(catalog, "meeting-prep")
			if err := os.MkdirAll(peer, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(peer, "SKILL.md"), []byte("# Another package\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if tc.rename {
				if err := os.Rename(filepath.Join(source, "skills", "python"), filepath.Join(source, "skills", "python-workflow")); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Remove(filepath.Join(source, "skills", "python", "SKILL.md")); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(filepath.Join(source, "skills", "python")); err != nil {
					t.Fatal(err)
				}
			}

			preview, err := runSync(t, source, home, false)
			if err != nil {
				t.Fatal(err)
			}
			var retired *configsync.Result
			for i := range preview {
				if preview[i].Spec == "skills/python" {
					retired = &preview[i]
					break
				}
			}
			if retired == nil || retired.Status != "changed" || retired.Reason != "removed retired link" {
				t.Fatalf("retired preview = %+v", retired)
			}
			if !strings.Contains(retired.Diff, "- symlink ~/.agents/skills/python ->") {
				t.Fatalf("unexpected retired diff: %q", retired.Diff)
			}
			if fi, err := os.Lstat(filepath.Join(catalog, "python")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
				t.Fatalf("preview mutated link: fi=%v err=%v", fi, err)
			}

			applied, err := runSync(t, source, home, true)
			if err != nil {
				t.Fatal(err)
			}
			foundChanged := false
			for _, r := range applied {
				if r.Spec == "skills/python" && r.Status == "changed" {
					foundChanged = true
				}
			}
			if !foundChanged {
				t.Fatalf("expected skills/python changed in apply: %+v", applied)
			}
			if _, err := os.Lstat(filepath.Join(catalog, "python")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("retired link still exists: err=%v", err)
			}
			peerData, err := os.ReadFile(filepath.Join(peer, "SKILL.md"))
			if err != nil || string(peerData) != "# Another package\n" {
				t.Fatalf("peer corrupted: %q %v", peerData, err)
			}
			if tc.rename {
				got, err := filepath.EvalSymlinks(filepath.Join(catalog, "python-workflow"))
				want, err2 := filepath.EvalSymlinks(filepath.Join(source, "skills", "python-workflow"))
				if err != nil || err2 != nil || got != want {
					t.Fatalf("renamed link = %q (%v), want %q (%v)", got, err, want, err2)
				}
			}

			again, err := runSync(t, source, home, true)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range again {
				if r.Status != "ok" {
					t.Fatalf("expected idempotent ok, got %+v", r)
				}
			}
		})
	}
}

func TestApplyPreservesRetiredNamesNowOwnedElsewhere(t *testing.T) {
	t.Parallel()

	for _, replacement := range []string{"directory", "link", "dangling-link", "file"} {
		t.Run(replacement, func(t *testing.T) {
			t.Parallel()
			source, home := setupSkillFixture(t)
			if _, err := runSync(t, source, home, true); err != nil {
				t.Fatal(err)
			}
			_ = os.Remove(filepath.Join(source, "skills", "python", "SKILL.md"))
			_ = os.Remove(filepath.Join(source, "skills", "python"))
			target := filepath.Join(home, ".agents", "skills", "python")
			if err := os.Remove(target); err != nil {
				t.Fatal(err)
			}
			elsewhere := filepath.Join(home, "library", "python")
			switch replacement {
			case "directory":
				if err := os.MkdirAll(target, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(target, "SKILL.md"), []byte("# Another owner\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			case "file":
				if err := os.WriteFile(target, []byte("preserve"), 0o644); err != nil {
					t.Fatal(err)
				}
			default:
				if replacement == "link" {
					if err := os.MkdirAll(elsewhere, 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(elsewhere, "SKILL.md"), []byte("# Another owner\n"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Symlink(elsewhere, target); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := runSync(t, source, home, true); err != nil {
				t.Fatal(err)
			}
			switch replacement {
			case "link", "dangling-link":
				got, err := os.Readlink(target)
				if err != nil || got != elsewhere {
					t.Fatalf("readlink = %q (%v), want %q", got, err, elsewhere)
				}
			case "directory":
				data, err := os.ReadFile(filepath.Join(target, "SKILL.md"))
				if err != nil || string(data) != "# Another owner\n" {
					t.Fatalf("directory = %q (%v)", data, err)
				}
			default:
				data, err := os.ReadFile(target)
				if err != nil || string(data) != "preserve" {
					t.Fatalf("file = %q (%v)", data, err)
				}
			}
		})
	}
}

func TestSourceRelocationRequiresExplicitLinkRepair(t *testing.T) {
	t.Parallel()

	source, home := setupSkillFixture(t)
	if _, err := runSync(t, source, home, true); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(filepath.Dir(source), "moved-source")
	if err := os.Rename(source, moved); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(home, ".agents", "skills", "python")
	if _, err := runSync(t, moved, home, true); err == nil || !strings.Contains(err.Error(), "belongs to another source") {
		t.Fatalf("expected relocation error, got %v", err)
	}
	if got, err := os.Readlink(target); err != nil || got != filepath.Join(source, "skills", "python") {
		t.Fatalf("link changed on error: %q (%v)", got, err)
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if _, err := runSync(t, moved, home, true); err != nil {
		t.Fatal(err)
	}
	if got, err := os.Readlink(target); err != nil || got != filepath.Join(moved, "skills", "python") {
		t.Fatalf("repaired link = %q (%v)", got, err)
	}
}

func TestApplyBlocksConflictingSkillOwners(t *testing.T) {
	t.Parallel()

	for _, conflict := range []string{"directory", "file", "dangling-link", "catalog-link"} {
		t.Run(conflict, func(t *testing.T) {
			t.Parallel()
			source, home := setupSkillFixture(t)
			catalog := filepath.Join(home, ".agents", "skills")
			if err := os.MkdirAll(catalog, 0o755); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(catalog, "python")
			missing := filepath.Join(home, "missing")
			switch conflict {
			case "directory":
				if err := os.MkdirAll(target, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(target, "SKILL.md"), []byte("preserve"), 0o644); err != nil {
					t.Fatal(err)
				}
			case "file":
				if err := os.WriteFile(target, []byte("preserve"), 0o644); err != nil {
					t.Fatal(err)
				}
			case "dangling-link":
				if err := os.Symlink(missing, target); err != nil {
					t.Fatal(err)
				}
			default:
				if err := os.Remove(catalog); err != nil {
					t.Fatal(err)
				}
				elsewhere := filepath.Join(home, "elsewhere")
				if err := os.MkdirAll(elsewhere, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(elsewhere, catalog); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(target, []byte("preserve"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := runSync(t, source, home, true); err == nil {
				t.Fatalf("expected conflict error for %s", conflict)
			}
			switch conflict {
			case "dangling-link":
				if got, err := os.Readlink(target); err != nil || got != missing {
					t.Fatalf("dangling link = %q (%v)", got, err)
				}
			case "directory":
				if data, err := os.ReadFile(filepath.Join(target, "SKILL.md")); err != nil || string(data) != "preserve" {
					t.Fatalf("directory = %q (%v)", data, err)
				}
			default:
				if data, err := os.ReadFile(target); err != nil || string(data) != "preserve" {
					t.Fatalf("file = %q (%v)", data, err)
				}
			}
		})
	}
}

func TestApplyIndividualSkillsPreservesOtherPackages(t *testing.T) {
	t.Parallel()

	source, home := setupSkillFixture(t)
	pkg, err := filepath.EvalSymlinks(filepath.Join(source, "skills", "python"))
	if err != nil {
		t.Fatal(err)
	}
	catalog := filepath.Join(home, ".agents", "skills")
	if err := os.MkdirAll(catalog, 0o755); err != nil {
		t.Fatal(err)
	}
	independent := filepath.Join(home, "independent")
	if err := os.MkdirAll(independent, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(independent, filepath.Join(catalog, "meeting-prep")); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := runSync(t, source, home, true); err != nil {
			t.Fatal(err)
		}
		if fi, err := os.Lstat(catalog); err != nil || fi.Mode()&os.ModeSymlink != 0 {
			t.Fatalf("catalog must stay real dir: %v %v", fi, err)
		}
		got, err := filepath.EvalSymlinks(filepath.Join(catalog, "python"))
		if err != nil || got != pkg {
			t.Fatalf("python link = %q (%v), want %q", got, err, pkg)
		}
		gotPeer, err := filepath.EvalSymlinks(filepath.Join(catalog, "meeting-prep"))
		if err != nil || gotPeer != independent {
			t.Fatalf("peer link = %q (%v), want %q", gotPeer, err, independent)
		}
	}
	_ = os.Remove(filepath.Join(catalog, "python"))
	if err := os.Symlink(independent, filepath.Join(catalog, "python")); err != nil {
		t.Fatal(err)
	}
	if _, err := runSync(t, source, home, true); err == nil || !strings.Contains(err.Error(), "belongs to another source") {
		t.Fatalf("expected collision error, got %v", err)
	}
	if got, err := filepath.EvalSymlinks(filepath.Join(catalog, "python")); err != nil || got != independent {
		t.Fatalf("foreign link modified: %q (%v)", got, err)
	}
}

func TestGlobCharactersInSourcePathProtectForeignOwners(t *testing.T) {
	t.Parallel()

	names := []string{
		"source[1]",
		"source]literal",
		"source*literal",
		"source?literal",
		`source\literal`,
		"source{one,two}",
		`source\[1]*?{one,two}literal`,
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			source, home := setupSkillFixture(t)
			moved := filepath.Join(filepath.Dir(source), name)
			if err := os.Rename(source, moved); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(home, ".agents", "skills", "python")
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				t.Fatal(err)
			}
			foreign := filepath.Join(home, "foreign-package")
			if err := os.MkdirAll(foreign, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(foreign, "SKILL.md"), []byte("preserve owner\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(foreign, target); err != nil {
				t.Fatal(err)
			}
			if _, err := runSync(t, moved, home, true); err == nil || !strings.Contains(err.Error(), "belongs to another source") {
				t.Fatalf("expected foreign owner error for %q, got %v", name, err)
			}
			if got, err := os.Readlink(target); err != nil || got != foreign {
				t.Fatalf("foreign link changed: %q (%v)", got, err)
			}
			if err := os.Remove(target); err != nil {
				t.Fatal(err)
			}
			if _, err := runSync(t, moved, home, true); err != nil {
				t.Fatal(err)
			}
			want, err := filepath.EvalSymlinks(filepath.Join(moved, "skills", "python"))
			if err != nil {
				t.Fatal(err)
			}
			if got, err := os.Readlink(target); err != nil || got != want {
				t.Fatalf("linked = %q (%v), want %q", got, err, want)
			}
		})
	}
}

func TestApplyRejectsFormerWholeCatalogLinkAndExistingHostSkillDir(t *testing.T) {
	t.Parallel()

	t.Run("whole-catalog-link", func(t *testing.T) {
		t.Parallel()
		source, home := setupSkillFixture(t)
		catalog := filepath.Join(home, ".agents", "skills")
		if err := os.MkdirAll(filepath.Dir(catalog), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(source, "skills"), catalog); err != nil {
			t.Fatal(err)
		}
		if _, err := runSync(t, source, home, true); err == nil || !strings.Contains(err.Error(), "must be a real directory") {
			t.Fatalf("expected real directory error, got %v", err)
		}
		if fi, err := os.Lstat(catalog); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("catalog symlink removed unexpectedly: %v %v", fi, err)
		}
	})

	t.Run("existing-host-skill-dir", func(t *testing.T) {
		t.Parallel()
		source, home := setupSkillFixture(t)
		personal := filepath.Join(home, ".gemini", "config", "skills", "personal")
		if err := os.MkdirAll(personal, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(personal, "SKILL.md"), []byte("# Personal\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := runSync(t, source, home, true); err == nil || !strings.Contains(err.Error(), "~/.gemini/config/skills already exists") {
			t.Fatalf("expected existing host skill dir error, got %v", err)
		}
		if data, err := os.ReadFile(filepath.Join(personal, "SKILL.md")); err != nil || string(data) != "# Personal\n" {
			t.Fatalf("personal skill modified: %q (%v)", data, err)
		}
	})
}

func TestSyncSkillLinksFailsClosedOnCatalogLstatError(t *testing.T) {
	t.Parallel()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "source")
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(filepath.Join(source, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(source, "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	// Making ~/.agents a regular file forces os.Lstat(~/.agents/skills) to fail with ENOTDIR.
	if err := os.WriteFile(filepath.Join(home, ".agents"), []byte("not-a-dir\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runSync(t, source, home, false); err == nil {
		t.Fatal("expected syncSkillLinks to fail closed on non-ENOENT catalog Lstat error")
	}
}
