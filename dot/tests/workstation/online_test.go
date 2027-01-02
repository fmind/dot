//go:build online

package workstation_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"io"
	"maps"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/repoops"
	"github.com/fmind/dot/dot/internal/testkit"
)

const (
	themeArchiveBaseURL   = "https://github.com/fmind/theme/archive/"
	maxThemeArchiveBytes  = 16 << 20
	maxMiseInstallerBytes = 4 << 20
)

var (
	themeRevRe          = regexp.MustCompile(`\{\{ \$rev := "([0-9a-f]{40})" \}\}`)
	themeArchiveSHARe   = regexp.MustCompile(`(?s)\["\.agents"\].*?checksum\.sha256\s*=\s*"([0-9a-f]{64})"`)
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

// TestOnlineThemeBlocks verifies the pinned .chezmoiexternal.toml.tmpl fmind/theme tarball checksum online.
// Symlink, dotfile, skill, ripgrep, and starship parity run offline against the pinned theme CLI in TestThemeAssetsAndInlineBlocksMatchCLI.
func TestOnlineThemeBlocks(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)

	tmplBytes, err := fsx.ReadRootFile(root, ".chezmoiexternal.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	tmpl := string(tmplBytes)
	revMatch := themeRevRe.FindStringSubmatch(tmpl)
	shaMatch := themeArchiveSHARe.FindStringSubmatch(tmpl)
	if len(revMatch) < 2 || len(shaMatch) < 2 {
		t.Fatal(".chezmoiexternal.toml.tmpl: missing pinned $rev or [.agents] checksum.sha256")
	}
	url := themeArchiveBaseURL + revMatch[1] + ".tar.gz"
	verifyHTTPSHA256(t, url, shaMatch[1], maxThemeArchiveBytes)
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
	url := "https://github.com/jdx/mise/releases/download/v" + string(verMatch[1]) + "/install.sh"
	verifyHTTPSHA256(t, url, string(shaMatch[1]), maxMiseInstallerBytes)
}

func verifyHTTPSHA256(t *testing.T, url, want string, maxBytes int64) {
	t.Helper()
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
	n, err := io.Copy(h, io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		t.Fatalf("read %s: %v", url, err)
	}
	if n > maxBytes {
		t.Fatalf("download %s exceeded %d bytes", url, maxBytes)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		t.Fatalf("%s SHA-256 = %s, want %s", url, got, want)
	}
}
