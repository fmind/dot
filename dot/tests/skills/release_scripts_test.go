package skills_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func writeExec(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("write executable %s: %v", name, err)
	}
}

func sha256Hex(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

type releaseFixture struct {
	repoDir  string
	fakeBin  string
	commit   string
	tarHash  string
	zipHash  string
	caskFile string
	jsonFile string
}

func setupReleaseFixture(t *testing.T, caskVersion, caskHash string) releaseFixture {
	t.Helper()
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	fakeBin := filepath.Join(root, "bin")
	assetsDir := filepath.Join(root, "assets")
	for _, d := range []string{repoDir, fakeBin, assetsDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	commit := "0123456789abcdef0123456789abcdef01234567"
	tarContent := "fake-tarball-payload\n"
	zipContent := "fake-zip-payload\n"
	tarName := "tool_2.1.0_linux_amd64.tar.gz"
	zipName := "tool_2.1.0_windows_amd64.zip"
	tarHash := sha256Hex(tarContent)
	zipHash := sha256Hex(zipContent)
	if caskHash == "" {
		caskHash = tarHash
	}

	writeFile(t, assetsDir, tarName, tarContent)
	writeFile(t, assetsDir, zipName, zipContent)
	writeFile(t, assetsDir, "checksums.txt", fmt.Sprintf("%s  %s\n%s  %s\n", tarHash, tarName, zipHash, zipName))

	writeFile(t, repoDir, "go.mod", "module github.com/acme/tool/v2\n\ngo 1.27\n")
	writeFile(t, repoDir, ".github/workflows/cd.yml", `name: CD
jobs:
  publish-taps:
    environment: release
    permissions: {}
    steps:
      - name: Trigger Homebrew tap update
        env:
          GH_TOKEN: ${{ secrets.WORKFLOW_DISPATCH_TOKEN }}
          TAG: ${{ github.ref_name }}
          REPO: acme/homebrew-tap
          WORKFLOW: update.yml
          TOOL: tool
        run: >-
          gh api -X POST "repos/${REPO}/actions/workflows/${WORKFLOW}/dispatches"
          -f "ref=main"
          -f "inputs[tool]=${TOOL}"
          -f "inputs[tag]=${TAG}"
      - name: Trigger Scoop bucket update
        env:
          GH_TOKEN: ${{ secrets.WORKFLOW_DISPATCH_TOKEN }}
          TAG: ${{ github.ref_name }}
          REPO: acme/scoop-bucket
          WORKFLOW: update.yml
          TOOL: tool
        run: >-
          gh api -X POST "repos/${REPO}/actions/workflows/${WORKFLOW}/dispatches"
          -f "ref=main"
          -f "inputs[tool]=${TOOL}"
          -f "inputs[tag]=${TAG}"
`)

	caskText := fmt.Sprintf(`cask "tool" do
  version "%s"
  on_linux do
    on_intel do
      sha256 "%s"
      url "https://github.com/acme/tool/releases/download/v#{version}/tool_#{version}_linux_amd64.tar.gz"
    end
  end
end
`, caskVersion, caskHash)
	scoopText := fmt.Sprintf(`{
  "version": "2.1.0",
  "architecture": {
    "64bit": {
      "url": "https://github.com/acme/tool/releases/download/v2.1.0/%s",
      "hash": "%s"
    }
  }
}
`, zipName, zipHash)

	caskB64 := base64.StdEncoding.EncodeToString([]byte(caskText))
	scoopB64 := base64.StdEncoding.EncodeToString([]byte(scoopText))
	stateDir := filepath.Join(root, "state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	caskFile := writeFile(t, stateDir, "cask.json", fmt.Sprintf(`{"content":%q}`, caskB64))
	jsonFile := writeFile(t, stateDir, "scoop.json", fmt.Sprintf(`{"content":%q}`, scoopB64))

	writeExec(t, fakeBin, "git", `#!/bin/sh
if [ "$1" = "remote" ] && [ "$2" = "get-url" ]; then
  printf 'git@github.com:acme/tool.git\n'
  exit 0
fi
exit 1
`)
	writeExec(t, fakeBin, "go", `#!/bin/sh
if [ "$1" = "list" ] && [ "$2" = "-m" ]; then
  mod="${3%@*}"
  tag="${3#*@}"
  printf '%s %s\n' "$mod" "$tag"
  exit 0
fi
exit 1
`)
	writeExec(t, fakeBin, "gh", fmt.Sprintf(`#!/bin/sh
set -eu
case "$1" in
  api)
    ep="$2"
    case "$ep" in
      repos/acme/tool/git/ref/tags/*)
        printf '{"object":{"type":"tag","sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}\n'
        ;;
      repos/acme/tool/git/tags/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa)
        printf '{"object":{"type":"commit","sha":"%s"}}\n'
        ;;
      repos/acme/homebrew-tap/contents/Casks/tool.rb*)
        cat %q
        ;;
      repos/acme/scoop-bucket/contents/bucket/tool.json*)
        cat %q
        ;;
      repos/*/actions/workflows/update.yml/runs*)
        printf '{"workflow_runs":[{"id":101,"status":"completed","conclusion":"success"}]}\n'
        ;;
      *)
        exit 1
        ;;
    esac
    ;;
  release)
    sub="$2"
    shift 2
    case "$sub" in
      view)
        tag="$1"
        prerelease="false"
        case "$tag" in
          *-*) prerelease="true" ;;
        esac
        printf '{"tagName":"%%s","isDraft":false,"isImmutable":true,"isPrerelease":%%s,"publishedAt":"2026-12-30T00:00:00Z","url":"https://github.com/acme/tool/releases/tag/%%s","assets":[{"name":"checksums.txt"},{"name":"%s"},{"name":"%s"}]}\n' "$tag" "$prerelease" "$tag"
        ;;
      verify)
        exit 0
        ;;
      verify-asset)
        test -f "$2"
        exit 0
        ;;
      download)
        dir=""
        while [ "$#" -gt 0 ]; do
          if [ "$1" = "--dir" ]; then
            dir="$2"
            shift 2
          else
            shift
          fi
        done
        cp %q/* "$dir"/
        ;;
      *)
        exit 1
        ;;
    esac
    ;;
  attestation)
    exit 0
    ;;
  repo)
    printf '{"isPrivate":false}\n'
    ;;
  *)
    exit 1
    ;;
esac
`, commit, caskFile, jsonFile, tarName, zipName, assetsDir))

	return releaseFixture{
		repoDir:  repoDir,
		fakeBin:  fakeBin,
		commit:   commit,
		tarHash:  tarHash,
		zipHash:  zipHash,
		caskFile: caskFile,
		jsonFile: jsonFile,
	}
}

func TestVerifyReleaseScriptContracts(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	pyBin := testkit.RequireNativeBinary(t, "python3")
	script := filepath.Join(root, "skills/git-delivery/scripts/verify_release.py")

	fx := setupReleaseFixture(t, "2.1.0", "")
	env := []string{"PATH=" + fx.fakeBin + string(os.PathListSeparator) + os.Getenv("PATH")}

	okRes := testkit.Run(t, testkit.RunOpts{Dir: fx.repoDir, Env: env}, pyBin, script, "v2.1.0", "--commit", fx.commit, "--require-immutable", "--json")
	if okRes.ExitCode != 0 {
		t.Fatalf("verify_release.py exit=%d stderr=%s stdout=%s", okRes.ExitCode, okRes.Stderr, okRes.Stdout)
	}
	var report struct {
		OK     bool   `json:"ok"`
		Repo   string `json:"repo"`
		Tag    string `json:"tag"`
		Checks []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"checks"`
	}
	if err := json.Unmarshal([]byte(okRes.Stdout), &report); err != nil {
		t.Fatalf("decode verify_release json: %v\n%s", err, okRes.Stdout)
	}
	if !report.OK || report.Repo != "acme/tool" || report.Tag != "v2.1.0" {
		t.Fatalf("unexpected report header: %+v", report)
	}
	gotChecks := make(map[string]string, len(report.Checks))
	for _, c := range report.Checks {
		gotChecks[c.Name] = c.Status
	}
	for _, want := range []string{"tag", "release", "checksums", "attestations", "tap:acme/homebrew-tap", "tap:acme/scoop-bucket", "go_proxy"} {
		if gotChecks[want] != "pass" {
			t.Fatalf("check %q = %q, want pass (all=%v)", want, gotChecks[want], gotChecks)
		}
	}

	preRes := testkit.Run(t, testkit.RunOpts{Dir: fx.repoDir, Env: env}, pyBin, script, "v2.1.0-rc.1", "--skip-assets", "--skip-go-proxy", "--json")
	if preRes.ExitCode != 0 {
		t.Fatalf("prerelease verify exit=%d stderr=%s", preRes.ExitCode, preRes.Stderr)
	}
	if !strings.Contains(preRes.Stdout, `"prerelease tag skips auto-discovered taps"`) {
		t.Fatalf("expected prerelease tap skip, got stdout=%s", preRes.Stdout)
	}

	badTag := testkit.Run(t, testkit.RunOpts{Dir: fx.repoDir, Env: env}, pyBin, script, "../bad")
	if badTag.ExitCode != 2 {
		t.Fatalf("invalid tag exit = %d, want 2 (stderr=%s)", badTag.ExitCode, badTag.Stderr)
	}

	badCommit := testkit.Run(t, testkit.RunOpts{Dir: fx.repoDir, Env: env}, pyBin, script, "v2.1.0", "--commit", strings.Repeat("f", 40))
	if badCommit.ExitCode != 1 || !strings.Contains(badCommit.Stderr, "expected") {
		t.Fatalf("commit mismatch exit=%d stderr=%q", badCommit.ExitCode, badCommit.Stderr)
	}
}

func TestVerifyReleaseScriptTapFailures(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	pyBin := testkit.RequireNativeBinary(t, "python3")
	script := filepath.Join(root, "skills/git-delivery/scripts/verify_release.py")

	staleFx := setupReleaseFixture(t, "2.0.0", "")
	staleEnv := []string{"PATH=" + staleFx.fakeBin + string(os.PathListSeparator) + os.Getenv("PATH")}
	staleRes := testkit.Run(t, testkit.RunOpts{Dir: staleFx.repoDir, Env: staleEnv}, pyBin, script, "v2.1.0", "--skip-go-proxy")
	if staleRes.ExitCode != 1 || !strings.Contains(staleRes.Stderr, "is at 2.0.0, expected 2.1.0") {
		t.Fatalf("stale tap exit=%d stderr=%q", staleRes.ExitCode, staleRes.Stderr)
	}

	badHashFx := setupReleaseFixture(t, "2.1.0", strings.Repeat("0", 64))
	badHashEnv := []string{"PATH=" + badHashFx.fakeBin + string(os.PathListSeparator) + os.Getenv("PATH")}
	badHashRes := testkit.Run(t, testkit.RunOpts{Dir: badHashFx.repoDir, Env: badHashEnv}, pyBin, script, "v2.1.0", "--skip-go-proxy")
	if badHashRes.ExitCode != 1 || !strings.Contains(badHashRes.Stderr, "SHA-256 mismatch") {
		t.Fatalf("tap hash mismatch exit=%d stderr=%q", badHashRes.ExitCode, badHashRes.Stderr)
	}
}

func TestVerifyReleaseScriptGoLibrary(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	pyBin := testkit.RequireNativeBinary(t, "python3")
	script := filepath.Join(root, "skills/git-delivery/scripts/verify_release.py")

	tmp := t.TempDir()
	repoDir := filepath.Join(tmp, "repo")
	fakeBin := filepath.Join(tmp, "bin")
	for _, d := range []string{repoDir, fakeBin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	commit := "0123456789abcdef0123456789abcdef01234567"
	writeFile(t, repoDir, "go.mod", "module github.com/acme/lib\n\ngo 1.27\n")
	writeFile(t, repoDir, ".github/workflows/cd.yml", "name: CD\njobs:\n  release:\n    steps:\n      - run: gh release create \"$TAG\"\n")

	writeExec(t, fakeBin, "git", `#!/bin/sh
if [ "$1" = "remote" ] && [ "$2" = "get-url" ]; then
  printf 'git@github.com:acme/lib.git\n'
  exit 0
fi
exit 1
`)
	writeExec(t, fakeBin, "go", `#!/bin/sh
if [ "$1" = "list" ] && [ "$2" = "-m" ]; then
  mod="${3%@*}"
  tag="${3#*@}"
  printf '%s %s\n' "$mod" "$tag"
  exit 0
fi
exit 1
`)
	writeExec(t, fakeBin, "gh", fmt.Sprintf(`#!/bin/sh
set -eu
case "$1" in
  api)
    case "$2" in
      repos/acme/lib/git/ref/tags/*)
        printf '{"object":{"type":"tag","sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}\n'
        ;;
      repos/acme/lib/git/tags/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa)
        printf '{"object":{"type":"commit","sha":"%s"}}\n'
        ;;
      *)
        exit 1
        ;;
    esac
    ;;
  release)
    case "$2" in
      view)
        printf '{"tagName":"%%s","isDraft":false,"isImmutable":true,"isPrerelease":false,"publishedAt":"2026-12-30T00:00:00Z","url":"https://github.com/acme/lib/releases/tag/%%s","assets":[]}\n' "$3" "$3"
        ;;
      verify)
        exit 0
        ;;
      *)
        exit 1
        ;;
    esac
    ;;
  repo)
    printf '{"isPrivate":false}\n'
    ;;
  *)
    exit 1
    ;;
esac
`, commit))

	env := []string{"PATH=" + fakeBin + string(os.PathListSeparator) + os.Getenv("PATH")}
	res := testkit.Run(t, testkit.RunOpts{Dir: repoDir, Env: env}, pyBin, script, "v0.7.0", "--commit", commit, "--require-immutable", "--json")
	if res.ExitCode != 0 {
		t.Fatalf("verify_release.py library exit=%d stderr=%s stdout=%s", res.ExitCode, res.Stderr, res.Stdout)
	}
	var report struct {
		OK     bool   `json:"ok"`
		Repo   string `json:"repo"`
		Tag    string `json:"tag"`
		Checks []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"checks"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &report); err != nil {
		t.Fatalf("decode verify_release json: %v\n%s", err, res.Stdout)
	}
	if !report.OK || report.Repo != "acme/lib" || report.Tag != "v0.7.0" {
		t.Fatalf("unexpected report header: %+v", report)
	}
	got := make(map[string]string, len(report.Checks))
	for _, c := range report.Checks {
		got[c.Name] = c.Status
	}
	for name, want := range map[string]string{
		"tag":      "pass",
		"release":  "pass",
		"assets":   "skipped",
		"taps":     "skipped",
		"go_proxy": "pass",
	} {
		if got[name] != want {
			t.Fatalf("check %q = %q, want %q (all=%v)", name, got[name], want, got)
		}
	}
}
