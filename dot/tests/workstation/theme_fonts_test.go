package workstation_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/testkit"
)

func renderExternals(tb testing.TB, tmpl string) map[string]map[string]any {
	tb.Helper()
	tmp := tb.TempDir()
	out := testkit.RunChezmoi(tb, tmp, "", tmpl, testkit.BaseEnv(tb, tmp), "execute-template")
	var parsed map[string]map[string]any
	if err := toml.Unmarshal([]byte(out), &parsed); err != nil {
		tb.Fatalf("parse rendered externals: %v\n%s", err, out)
	}
	return parsed
}

func TestFontInstallationTargets(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	rawBytes, err := os.ReadFile(filepath.Join(root, ".chezmoiexternal.toml.tmpl"))
	if err != nil {
		t.Fatal(err)
	}
	shaRe := regexp.MustCompile(`^[0-9a-f]{64}$`)
	pinRe := regexp.MustCompile(`/[0-9a-f]{40}(?:/|\.tar\.gz$)`)

	for _, tc := range []struct {
		platform, prefix string
	}{
		{"linux", ".local/share/fonts"},
		{"darwin", "Library/Fonts"},
	} {
		t.Run(tc.platform, func(t *testing.T) {
			t.Parallel()
			tmpl := "{{ with dict \"chezmoi\" (dict \"os\" \"" + tc.platform + "\") }}\n" + string(rawBytes) + "\n{{ end }}"
			targets := renderExternals(t, tmpl)
			for _, family := range []string{"GoogleSans", "GoogleSansCodeOfficial", "GoogleSansCode"} {
				entry, ok := targets[tc.prefix+"/"+family]
				if !ok {
					t.Fatalf("missing font target %s/%s", tc.prefix, family)
				}
				if entry["type"] != "archive" {
					t.Fatalf("%s type = %v, want archive", family, entry["type"])
				}
				url, _ := entry["url"].(string)
				if !strings.Contains(url, "/releases/download/v") {
					t.Fatalf("%s url missing release tag: %s", family, url)
				}
				cs, _ := entry["checksum"].(map[string]any)
				sha, _ := cs["sha256"].(string)
				if !shaRe.MatchString(sha) {
					t.Fatalf("%s invalid sha256: %q", family, sha)
				}
			}
			if _, ok := targets[tc.prefix+"/GoogleSans-OFL.txt"]; !ok {
				t.Fatalf("missing %s/GoogleSans-OFL.txt", tc.prefix)
			}
			offInc, _ := targets[tc.prefix+"/GoogleSansCodeOfficial"]["include"].([]any)
			if !slices.ContainsFunc(offInc, func(v any) bool { return v == "OFL.txt" }) {
				t.Fatalf("GoogleSansCodeOfficial missing OFL.txt include: %v", offInc)
			}
			for target, entry := range targets {
				url, _ := entry["url"].(string)
				if !strings.HasPrefix(url, "https://") {
					t.Fatalf("%s url must be https: %s", target, url)
				}
				if _, hasRefresh := entry["refreshPeriod"]; hasRefresh {
					t.Fatalf("%s must not set refreshPeriod", target)
				}
				cs, _ := entry["checksum"].(map[string]any)
				sha, _ := cs["sha256"].(string)
				if !shaRe.MatchString(sha) {
					t.Fatalf("%s invalid sha256: %q", target, sha)
				}
				if !pinRe.MatchString(url) && !strings.Contains(url, "/releases/download/v") {
					t.Fatalf("%s url not pinned: %s", target, url)
				}
			}
		})
	}
}

func TestThemeExternalsAndSkillReferences(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	rawBytes, err := os.ReadFile(filepath.Join(root, ".chezmoiexternal.toml.tmpl"))
	if err != nil {
		t.Fatal(err)
	}
	externals := renderExternals(t, string(rawBytes))
	var themeKeys []string
	for target, entry := range externals {
		if url, _ := entry["url"].(string); strings.Contains(url, "fmind/theme") {
			themeKeys = append(themeKeys, target)
		}
	}
	if diff := cmp.Diff([]string{".agents"}, themeKeys); diff != "" {
		t.Fatalf("theme targets mismatch (-want +got):\n%s", diff)
	}
	agents := externals[".agents"]
	if agents["type"] != "archive" {
		t.Fatalf(".agents type = %v, want archive", agents["type"])
	}
	if strip, ok := agents["stripComponents"].(int64); !ok || strip != 1 {
		t.Fatalf(".agents stripComponents = %#v, want 1", agents["stripComponents"])
	}
	rawInc, _ := agents["include"].([]any)
	includes := make(map[string]bool, len(rawInc))
	for _, v := range rawInc {
		if s, ok := v.(string); ok {
			includes[s] = true
		}
	}
	for _, req := range []string{"*/DESIGN.md", "*/themes/typst/fmind.typ"} {
		if !includes[req] {
			t.Fatalf(".agents include missing %q", req)
		}
	}

	deployedThemes := make(map[string]bool)
	deployedThemeDirs := make(map[string]bool)
	for pat := range includes {
		if strings.HasPrefix(pat, "*/themes/") && !strings.Contains(pat, "{") && strings.Count(pat, "/") >= 3 {
			rel := ".agents/" + strings.TrimPrefix(pat, "*/")
			deployedThemes[rel] = true
			if dir := filepath.ToSlash(filepath.Dir(rel)); dir != ".agents/themes" {
				deployedThemeDirs[dir] = true
			}
		}
	}

	var symlinks []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		name := filepath.Base(path)
		if !strings.HasPrefix(name, "symlink_") || !strings.HasSuffix(name, ".tmpl") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "/.agents/themes/") {
			symlinks = append(symlinks, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(symlinks) < 16 {
		t.Fatalf("expected >=16 theme symlinks, got %d", len(symlinks))
	}
	tmp := t.TempDir()
	env := testkit.BaseEnv(t, tmp)
	var batch strings.Builder
	for i, p := range symlinks {
		tmpl, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if i > 0 {
			batch.WriteString("\n__DOT_TMPL_SEP__\n")
		}
		batch.Write(tmpl)
	}
	parts := strings.Split(testkit.RunChezmoi(t, tmp, "", batch.String(), env, "execute-template"), "\n__DOT_TMPL_SEP__\n")
	if len(parts) != len(symlinks) {
		t.Fatalf("batched template count = %d, want %d", len(parts), len(symlinks))
	}
	for i, p := range symlinks {
		rendered := strings.TrimSpace(parts[i])
		if !strings.HasPrefix(rendered, tmp+"/.agents/themes/") {
			t.Fatalf("%s -> %q (expected prefix %s/.agents/themes/)", p, rendered, tmp)
		}
		_, tail, _ := strings.Cut(rendered, "/.agents/themes/")
		target := ".agents/themes/" + tail
		if !deployedThemes[target] && !deployedThemeDirs[target] {
			t.Fatalf("%s -> %q not in deployedThemes", p, target)
		}
	}

	refRe := regexp.MustCompile(`~/\.agents/themes/(?:\{([^}]+)\}|([\w-]+))/([\w.-]+\.\w+)`)
	referenced := make(map[string]bool)
	err = filepath.WalkDir(filepath.Join(root, "skills"), func(path string, d fs.DirEntry, err error) error {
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
				referenced[".agents/themes/"+strings.TrimSpace(dir)+"/"+m[3]] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(referenced) == 0 {
		t.Fatal("expected theme references under skills/")
	}
	for ref := range referenced {
		if !deployedThemes[ref] {
			t.Fatalf("skill references undeployed theme file %q", ref)
		}
	}
}
