package workstation_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestThemeSymlinksAreStaticRelative(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	if symlinks := collectThemeSymlinkTargets(t, root); len(symlinks) == 0 {
		t.Fatal("expected static theme symlinks")
	}
	if dotRefs := collectDotfileThemeRefs(t, root); len(dotRefs) == 0 {
		t.Fatal("expected direct theme references in managed dotfiles")
	}
	if refs := collectSkillThemeRefs(t, root); len(refs) == 0 {
		t.Fatal("expected theme references under skills/")
	}
}

func TestThemeCollectorsWalkRepoNamedDot(t *testing.T) {
	t.Parallel()
	repoDir := filepath.Join(t.TempDir(), "dot")
	symPath := filepath.Join(repoDir, "dot_config/bat/themes/symlink_fmind.tmTheme")
	refPath := filepath.Join(repoDir, "dot_config/fish/conf.d/env.fish")
	for p, content := range map[string]string{
		symPath: "../../../.agents/themes/bat/fmind.tmTheme\n",
		refPath: "set -gx FZF_DEFAULT_OPTS_FILE \"$HOME/.agents/themes/fzf/fmind.conf\"\n",
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := collectThemeSymlinkTargets(t, repoDir); len(got) != 1 || got[0] != "themes/bat/fmind.tmTheme" {
		t.Fatalf("collectThemeSymlinkTargets on repo named dot = %v, want [themes/bat/fmind.tmTheme]", got)
	}
	if got := collectDotfileThemeRefs(t, repoDir); len(got) != 1 || got[0] != "themes/fzf/fmind.conf" {
		t.Fatalf("collectDotfileThemeRefs on repo named dot = %v, want [themes/fzf/fmind.conf]", got)
	}
}

func collectThemeSymlinkTargets(tb testing.TB, root string) []string {
	tb.Helper()
	var targets []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (d.Name() == ".git" || d.Name() == "dot") {
				return filepath.SkipDir
			}
			return nil
		}
		name := filepath.Base(path)
		if !strings.HasPrefix(name, "symlink_") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !strings.Contains(string(data), ".agents/themes/") {
			return nil
		}
		if strings.HasSuffix(name, ".tmpl") {
			tb.Errorf("%s must be a static relative symlink without .tmpl", path)
		}
		linkTarget := strings.TrimSpace(string(data))
		if filepath.IsAbs(linkTarget) {
			tb.Fatalf("%s must use a relative target, got %q", path, linkTarget)
		}
		relSrc, err := filepath.Rel(root, path)
		if err != nil {
			tb.Fatal(err)
		}
		destRel := chezmoiTargetRel(relSrc)
		resolved := filepath.ToSlash(filepath.Clean(filepath.Join(filepath.Dir(destRel), linkTarget)))
		if !strings.HasPrefix(resolved, ".agents/themes/") {
			tb.Fatalf("%s (dest %s -> %q) resolved to %q, expected .agents/themes/...", path, destRel, linkTarget, resolved)
		}
		targets = append(targets, strings.TrimPrefix(resolved, ".agents/"))
		return nil
	})
	if err != nil {
		tb.Fatal(err)
	}
	slices.Sort(targets)
	return slices.Compact(targets)
}

func collectDotfileThemeRefs(tb testing.TB, root string) []string {
	tb.Helper()
	refRe := regexp.MustCompile(`(?:~|\$HOME)/\.agents/themes/([\w-]+)/([\w.-]+\.\w+)`)
	var refs []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root {
				switch d.Name() {
				case ".git", ".agents", "dot", "skills":
					return filepath.SkipDir
				}
			}
			return nil
		}
		name := filepath.Base(path)
		if strings.HasPrefix(name, "symlink_") || name == "mise.lock" || name == "lazy-lock.json" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range refRe.FindAllStringSubmatch(string(data), -1) {
			refs = append(refs, "themes/"+m[1]+"/"+m[2])
		}
		return nil
	})
	if err != nil {
		tb.Fatal(err)
	}
	slices.Sort(refs)
	return slices.Compact(refs)
}

func collectSkillThemeRefs(tb testing.TB, root string) []string {
	tb.Helper()
	refRe := regexp.MustCompile(`~/\.agents/themes/(?:\{([^}]+)\}|([\w-]+))/([\w.-]+\.\w+)`)
	var refs []string
	err := filepath.WalkDir(filepath.Join(root, "skills"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "__pycache__" || d.Name() == ".venv" {
				return filepath.SkipDir
			}
			return nil
		}
		switch filepath.Ext(path) {
		case ".md", ".tape", ".toml", ".py", ".sh":
		default:
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range refRe.FindAllStringSubmatch(string(data), -1) {
			dirs := []string{m[2]}
			if m[1] != "" {
				dirs = strings.Split(m[1], ",")
			}
			for _, dir := range dirs {
				refs = append(refs, "themes/"+strings.TrimSpace(dir)+"/"+m[3])
			}
		}
		return nil
	})
	if err != nil {
		tb.Fatal(err)
	}
	slices.Sort(refs)
	return slices.Compact(refs)
}

func chezmoiTargetRel(srcRel string) string {
	parts := strings.Split(filepath.ToSlash(srcRel), "/")
	for i, part := range parts {
		part = strings.TrimPrefix(part, "private_")
		part = strings.TrimPrefix(part, "symlink_")
		if rest, ok := strings.CutPrefix(part, "dot_"); ok {
			part = "." + rest
		}
		parts[i] = part
	}
	return strings.Join(parts, "/")
}
