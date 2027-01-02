package workstation_test

import (
	"encoding/json/v2"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/fsx"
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

func TestThemeAssetsAndInlineBlocksMatchCLI(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	themeBin := testkit.RequireNativeBinary(t, "theme")

	// 1. DESIGN.md, every static theme symlink target, dotfile ref, and skill ref exist in the pinned theme CLI.
	listRes := testkit.Run(t, testkit.RunOpts{Timeout: 30 * time.Second}, themeBin, "list", "--json")
	if listRes.ExitCode != 0 {
		t.Fatalf("theme list --json failed (%d):\n%s\n%s", listRes.ExitCode, listRes.Stdout, listRes.Stderr)
	}
	var listed struct {
		Assets []struct {
			Path string `json:"path"`
		} `json:"assets"`
	}
	if err := json.Unmarshal([]byte(listRes.Stdout), &listed); err != nil {
		t.Fatalf("parse theme list --json: %v", err)
	}
	assetSet := make(map[string]bool, len(listed.Assets))
	dirSet := make(map[string]bool)
	for _, a := range listed.Assets {
		assetSet[a.Path] = true
		for dir := filepath.ToSlash(filepath.Dir(filepath.FromSlash(a.Path))); dir != "." && dir != "/"; dir = filepath.ToSlash(filepath.Dir(filepath.FromSlash(dir))) {
			dirSet[dir] = true
		}
	}
	hasAssetOrDir := func(rel string) bool {
		return assetSet[rel] || dirSet[rel]
	}

	if !hasAssetOrDir("DESIGN.md") {
		t.Error("DESIGN.md missing from pinned theme CLI")
	}
	for _, rel := range collectThemeSymlinkTargets(t, root) {
		if !hasAssetOrDir(rel) {
			t.Errorf("theme symlink target missing from pinned theme CLI: %s", rel)
		}
	}
	for _, rel := range collectDotfileThemeRefs(t, root) {
		if !hasAssetOrDir(rel) {
			t.Errorf("dotfile theme reference missing from pinned theme CLI: %s", rel)
		}
	}
	for _, rel := range collectSkillThemeRefs(t, root) {
		if !hasAssetOrDir(rel) {
			t.Errorf("skill theme reference missing from pinned theme CLI: %s", rel)
		}
	}

	// 2. Inline ripgrep color flags match pinned themes/ripgrep/fmind.ripgreprc offline.
	rgRes := testkit.Run(t, testkit.RunOpts{Timeout: 30 * time.Second}, themeBin, "show", "themes/ripgrep/fmind.ripgreprc")
	if rgRes.ExitCode != 0 {
		t.Fatalf("theme show ripgrep failed (%d): %s", rgRes.ExitCode, rgRes.Stderr)
	}
	localRgBytes, err := fsx.ReadRootFile(root, "dot_config/ripgrep/config")
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(ripgrepColors(rgRes.Stdout), ripgrepColors(string(localRgBytes))); diff != "" {
		t.Errorf("dot_config/ripgrep/config colors differ from pinned theme CLI (-upstream +local):\n%s", diff)
	}

	// 3. Inline starship palette blocks match pinned themes/starship/fmind.toml offline.
	starRes := testkit.Run(t, testkit.RunOpts{Timeout: 30 * time.Second}, themeBin, "show", "themes/starship/fmind.toml")
	if starRes.ExitCode != 0 {
		t.Fatalf("theme show starship failed (%d): %s", starRes.ExitCode, starRes.Stderr)
	}
	localStarBytes, err := fsx.ReadRootFile(root, "dot_config/starship.toml")
	if err != nil {
		t.Fatal(err)
	}
	var upStar, localStar map[string]any
	if err := toml.Unmarshal([]byte(starRes.Stdout), &upStar); err != nil {
		t.Fatalf("parse upstream starship theme: %v", err)
	}
	if err := toml.Unmarshal(localStarBytes, &localStar); err != nil {
		t.Fatalf("parse dot_config/starship.toml: %v", err)
	}
	for _, key := range []string{"palette", "palettes"} {
		if diff := cmp.Diff(upStar[key], localStar[key]); diff != "" {
			t.Errorf("dot_config/starship.toml %s differs from pinned theme CLI (-upstream +local):\n%s", key, diff)
		}
	}
}

func ripgrepColors(text string) []string {
	var colors []string
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "--colors=") {
			colors = append(colors, line)
		}
	}
	return colors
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
	refRe := regexp.MustCompile(`(?:(?:~|\$HOME)/\.agents/)?themes/(?:\{([^}]+)\}|([\w-]+))/([\w.-]+\.\w+)`)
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
