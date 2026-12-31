//go:build online

package workstation_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/repoops"
	"github.com/fmind/dot/dot/internal/testkit"
)

const (
	themeRepoURL          = "https://github.com/fmind/theme"
	maxMiseInstallerBytes = 4 << 20
)

var (
	themeRevRe          = regexp.MustCompile(`\{\{ \$rev := "([0-9a-f]{40})" \}\}`)
	installMiseVerRe    = regexp.MustCompile(`(?m)^MINIMUM_MISE_VERSION="([0-9.]+)"$`)
	installMiseSHA256Re = regexp.MustCompile(`(?m)^MISE_INSTALLER_SHA256="([0-9a-f]{64})"$`)
)

func isolatedGlobalMiseEnv(t *testing.T, ws, cfg, physRoot string) []string {
	t.Helper()
	envMap := testkit.EnvMap(testkit.RealHomeEnv(t))
	delete(envMap, "MISE_IGNORED_CONFIG_PATHS")
	maps.Copy(envMap, repoops.IsolatedGlobalMiseEnv(ws, cfg, physRoot, "1"))
	return testkit.MapToEnv(envMap)
}

func TestOnlineMiseAudit(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	physRoot := fsx.EvalReal(root)
	miseBin := testkit.RequireNativeBinary(t, "mise")
	ws, cfg := stageGlobalMise(t, root)
	env := isolatedGlobalMiseEnv(t, ws, cfg, physRoot)

	type auditVuln struct {
		Tool    string   `json:"tool"`
		Version string   `json:"version"`
		ID      string   `json:"id"`
		Fixed   []string `json:"fixed"`
	}
	type auditReport struct {
		Vulnerabilities []auditVuln `json:"vulnerabilities"`
	}
	for _, tc := range []struct {
		name string
		dir  string
		args []string
	}{
		{"repo", physRoot, []string{"audit", "--no-global", "--json"}},
		{"global", cfg, []string{"audit", "--json"}},
	} {
		res := testkit.Run(t, testkit.RunOpts{
			Dir:     tc.dir,
			Env:     env,
			Timeout: 180 * time.Second,
		}, miseBin, tc.args...)
		var doc auditReport
		if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil {
			t.Fatalf("mise %s (%s) invalid JSON (exit %d): %v\n%s\n%s", strings.Join(tc.args, " "), tc.name, res.ExitCode, err, res.Stdout, res.Stderr)
		}
		if res.ExitCode != 0 && len(doc.Vulnerabilities) == 0 {
			t.Fatalf("mise %s (%s) exited %d without reporting vulnerabilities\n%s\n%s", strings.Join(tc.args, " "), tc.name, res.ExitCode, res.Stdout, res.Stderr)
		}
		for _, v := range doc.Vulnerabilities {
			if len(v.Fixed) > 0 {
				t.Errorf("fixable advisory (%s): %s@%s %s (fixed: %s)", tc.name, v.Tool, v.Version, v.ID, strings.Join(v.Fixed, ", "))
			} else {
				t.Logf("unfixed advisory (%s): %s@%s %s", tc.name, v.Tool, v.Version, v.ID)
			}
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

func TestOnlineThemeBlocks(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	gitBin := testkit.RequireNativeBinary(t, "git")

	tmplBytes, err := fsx.ReadRootFile(root, ".chezmoiexternal.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	tmpl := string(tmplBytes)
	m := themeRevRe.FindStringSubmatch(tmpl)
	if len(m) < 2 {
		t.Fatal(".chezmoiexternal.toml.tmpl: missing pinned $rev")
	}
	rev := m[1]

	// Shallow-fetch the pinned fmind/theme commit into an isolated directory.
	themeDir := filepath.Join(t.TempDir(), "theme")
	if err := os.MkdirAll(themeDir, 0o750); err != nil {
		t.Fatal(err)
	}
	gitEnv := testkit.RealHomeEnv(t, "GIT_TERMINAL_PROMPT=0")
	for _, args := range [][]string{
		{"init", "-q"},
		{"fetch", "--quiet", "--depth", "1", themeRepoURL, rev},
		{"checkout", "--quiet", "--detach", "FETCH_HEAD"},
	} {
		res := testkit.Run(t, testkit.RunOpts{Dir: themeDir, Env: gitEnv, Timeout: 60 * time.Second}, gitBin, args...)
		if res.ExitCode != 0 {
			t.Fatalf("git %s failed (%d):\n%s\n%s", strings.Join(args, " "), res.ExitCode, res.Stdout, res.Stderr)
		}
	}

	// 1. DESIGN.md, every repo theme symlink target, direct dotfile ref, and skill theme ref exist in the pinned theme commit.
	if _, err := os.Stat(filepath.Join(themeDir, "DESIGN.md")); err != nil {
		t.Errorf("DESIGN.md missing upstream at %s: %v", rev, err)
	}
	for _, rel := range collectThemeSymlinkTargets(t, root) {
		if _, err := os.Stat(filepath.Join(themeDir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("theme symlink target missing upstream at %s: %s", rev, rel)
		}
	}
	for _, rel := range collectDotfileThemeRefs(t, root) {
		if _, err := os.Stat(filepath.Join(themeDir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("dotfile theme reference missing upstream at %s: %s", rev, rel)
		}
	}
	for _, rel := range collectSkillThemeRefs(t, root) {
		if _, err := os.Stat(filepath.Join(themeDir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("skill theme reference missing upstream at %s: %s", rev, rel)
		}
	}

	// 2. Inline ripgrep color flags match upstream themes/ripgrep/fmind.ripgreprc.
	upRgBytes, err := fsx.ReadRootFile(themeDir, "themes/ripgrep/fmind.ripgreprc")
	if err != nil {
		t.Fatal(err)
	}
	localRgBytes, err := fsx.ReadRootFile(root, "dot_config/ripgrep/config")
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(ripgrepColors(string(upRgBytes)), ripgrepColors(string(localRgBytes))); diff != "" {
		t.Errorf("dot_config/ripgrep/config colors differ from fmind/theme %s (-upstream +local):\n%s", rev, diff)
	}

	// 3. Inline starship palette blocks match upstream themes/starship/fmind.toml.
	upStarBytes, err := fsx.ReadRootFile(themeDir, "themes/starship/fmind.toml")
	if err != nil {
		t.Fatal(err)
	}
	localStarBytes, err := fsx.ReadRootFile(root, "dot_config/starship.toml")
	if err != nil {
		t.Fatal(err)
	}
	var upStar, localStar map[string]any
	if err := toml.Unmarshal(upStarBytes, &upStar); err != nil {
		t.Fatalf("parse upstream starship theme: %v", err)
	}
	if err := toml.Unmarshal(localStarBytes, &localStar); err != nil {
		t.Fatalf("parse dot_config/starship.toml: %v", err)
	}
	for _, key := range []string{"palette", "palettes"} {
		if diff := cmp.Diff(upStar[key], localStar[key]); diff != "" {
			t.Errorf("dot_config/starship.toml %s differs from fmind/theme %s (-upstream +local):\n%s", key, rev, diff)
		}
	}
}

func TestOnlineMiseInstallerChecksum(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	raw, err := fsx.ReadRootFile(root, "install.sh")
	if err != nil {
		t.Fatal(err)
	}
	verMatch := installMiseVerRe.FindSubmatch(raw)
	shaMatch := installMiseSHA256Re.FindSubmatch(raw)
	if len(verMatch) < 2 || len(shaMatch) < 2 {
		t.Fatal("install.sh missing MINIMUM_MISE_VERSION or MISE_INSTALLER_SHA256")
	}
	ver, want := string(verMatch[1]), string(shaMatch[1])
	url := "https://github.com/jdx/mise/releases/download/v" + ver + "/install.sh"
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("download %s: %v", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("download %s: HTTP %s", url, resp.Status)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(resp.Body, maxMiseInstallerBytes+1))
	if err != nil {
		t.Fatalf("read %s: %v", url, err)
	}
	if n > maxMiseInstallerBytes {
		t.Fatalf("download %s exceeded %d bytes", url, maxMiseInstallerBytes)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		t.Fatalf("install.sh MISE_INSTALLER_SHA256 = %s, upstream v%s install.sh is %s", want, ver, got)
	}
}
