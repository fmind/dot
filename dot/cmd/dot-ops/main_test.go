package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/contextbudget"
)

func TestLatestThemeTag(t *testing.T) {
	t.Parallel()
	const (
		sha1 = "1111111111111111111111111111111111111111"
		sha2 = "2222222222222222222222222222222222222222"
		sha3 = "3333333333333333333333333333333333333333"
		sha4 = "4444444444444444444444444444444444444444"
	)
	ls := strings.Join([]string{
		sha1 + "\trefs/tags/v1.9.0",
		sha2 + "\trefs/tags/v1.10.0",
		sha3 + "\trefs/tags/v1.10.0^{}",
		sha4 + "\trefs/tags/v2.0.0-rc.1",
	}, "\n")
	tag, sha, err := latestThemeTag(ls)
	if err != nil {
		t.Fatal(err)
	}
	if tag != "v1.10.0" || sha != sha3 {
		t.Fatalf("latestThemeTag = (%q, %q), want (v1.10.0, %s)", tag, sha, sha3)
	}
	if _, _, err := latestThemeTag(sha1 + "\trefs/tags/not-semver\n"); err == nil {
		t.Fatal("expected error when no vX.Y.Z tag exists")
	}
}

func TestRewriteThemePin(t *testing.T) {
	t.Parallel()
	oldRev := strings.Repeat("a", 40)
	newRev := strings.Repeat("b", 40)
	oldSum := strings.Repeat("1", 64)
	newSum := strings.Repeat("2", 64)
	fontSum := strings.Repeat("9", 64)
	in := strings.Join([]string{
		`{{ $rev := "` + oldRev + `" }}`,
		`[".agents"]`,
		`    url = "https://github.com/fmind/theme/archive/{{ $rev }}.tar.gz"`,
		`    checksum.sha256 = "` + oldSum + `"`,
		`["fonts"]`,
		`    url = "https://example.com/font.zip"`,
		`    checksum.sha256 = "` + fontSum + `"`,
	}, "\n")
	got, err := rewriteThemePin(in, newRev, newSum)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.ReplaceAll(strings.ReplaceAll(in, oldRev, newRev), oldSum, newSum)
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("rewriteThemePin mismatch (-want +got):\n%s", diff)
	}
	if _, err := rewriteThemePin("no pins here", newRev, newSum); err == nil {
		t.Fatal("expected error on missing pins")
	}
}

func TestParseSidecarPathsAndReplaceExactLocks(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	stage := filepath.Join(tmp, "stage")
	sidecar := filepath.Join(stage, "locks", "npm-mermaid", "13.0.0")
	if err := os.MkdirAll(sidecar, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sidecar, "package.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal([]map[string]any{{
		"root": filepath.Join(stage, "locks"),
		"sidecars": []map[string]any{{
			"path":   sidecar,
			"exists": true,
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	rels, err := parseSidecarPaths(raw, stage)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([]string{"npm-mermaid/13.0.0"}, rels); diff != "" {
		t.Fatalf("parseSidecarPaths mismatch (-want +got):\n%s", diff)
	}

	// Reject traversal outside locks/.
	badRaw, err := json.Marshal([]map[string]any{{
		"sidecars": []map[string]any{{
			"path":   filepath.Join(stage, "..", "escape"),
			"exists": true,
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseSidecarPaths(badRaw, stage); err == nil {
		t.Fatal("expected error for path outside locks/")
	}

	// Replace existing exact_locks and confirm stale version is removed.
	dst := filepath.Join(tmp, "exact_locks")
	stale := filepath.Join(dst, "npm-mermaid", "12.0.0")
	if err := os.MkdirAll(stale, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := replaceExactLocks(filepath.Join(stage, "locks"), dst, rels); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected stale sidecar removed, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "npm-mermaid", "13.0.0", "package.json")); err != nil {
		t.Fatalf("expected new sidecar copied: %v", err)
	}
}

func TestPinAndGuideReplacers(t *testing.T) {
	t.Parallel()
	tomlIn := "[tools]\ngo = \"1.26\"\npython = \"3.14\"\n\"pypi:pytest\" = { version = \"latest\", python = \"3.14\" }\n[other]\ngo = \"keep\"\n"
	tomlGot := replaceTOMLSectionPin(tomlIn, "tools", pinTomlGoLineRe, "1.27")
	tomlGot = replaceTOMLSectionPin(tomlGot, "tools", pinTomlPyLineRe, "3.15")
	tomlGot = replaceTOMLSectionPin(tomlGot, "tools", pinTomlPyPIPyRe, "3.15")
	tomlWant := "[tools]\ngo = \"1.27\"\npython = \"3.15\"\n\"pypi:pytest\" = { version = \"latest\", python = \"3.15\" }\n[other]\ngo = \"keep\"\n"
	if tomlGot != tomlWant {
		t.Fatalf("replaceTOMLSectionPin mismatch:\ngot:\n%s\nwant:\n%s", tomlGot, tomlWant)
	}

	wfIn := "steps:\n  - uses: jdx/mise-action@deadbeef\n    with:\n      min_version: \"2026.1.1\"\n  - uses: other/action@1234\n    with:\n      min_version: \"keep\"\n"
	wfGot := replaceWorkflowStepPin(wfIn, "jdx/mise-action@", pinWfMiseMinVerRe, "2026.12.12")
	wfWant := "steps:\n  - uses: jdx/mise-action@deadbeef\n    with:\n      min_version: \"2026.12.12\"\n  - uses: other/action@1234\n    with:\n      min_version: \"keep\"\n"
	if wfGot != wfWant {
		t.Fatalf("replaceWorkflowStepPin mismatch:\ngot:\n%s\nwant:\n%s", wfGot, wfWant)
	}

	installGot := replaceSingleRegexPin("MINIMUM_MISE_VERSION=\"2026.1.1\"\n", pinInstallMiseRe, "2026.12.12")
	if installGot != "MINIMUM_MISE_VERSION=\"2026.12.12\"\n" {
		t.Fatalf("replaceSingleRegexPin got %q", installGot)
	}

	oldHash := strings.Repeat("a", 64)
	newHash := strings.Repeat("b", 64)
	installScript := "MINIMUM_MISE_VERSION=\"2026.12.12\"\nMISE_INSTALLER_SHA256=\"" + oldHash + "\"\n"
	fetchCalls := 0
	noopFetcher := func(_ context.Context, _ string) (string, error) {
		fetchCalls++
		return newHash, nil
	}
	sameOut, err := updateInstallMisePin(t.Context(), installScript, "2026.12.12", noopFetcher)
	if err != nil || sameOut != installScript || fetchCalls != 0 {
		t.Fatalf("unchanged install pin = (%q, %v, calls=%d), want unchanged with 0 fetches", sameOut, err, fetchCalls)
	}
	var fetchedURL string
	bumpedOut, err := updateInstallMisePin(t.Context(), installScript, "2027.1.1", func(_ context.Context, url string) (string, error) {
		fetchedURL = url
		return newHash, nil
	})
	if err != nil {
		t.Fatalf("updateInstallMisePin bump failed: %v", err)
	}
	wantBumped := "MINIMUM_MISE_VERSION=\"2027.1.1\"\nMISE_INSTALLER_SHA256=\"" + newHash + "\"\n"
	if bumpedOut != wantBumped || fetchedURL != "https://github.com/jdx/mise/releases/download/v2027.1.1/install.sh" {
		t.Fatalf("bumped install pin = (%q, url=%q), want (%q)", bumpedOut, fetchedURL, wantBumped)
	}
	if _, err := updateInstallMisePin(t.Context(), installScript, "2027.1.1", func(_ context.Context, _ string) (string, error) {
		return "", errors.New("network down")
	}); err == nil {
		t.Fatal("expected fetch error to fail closed on MINIMUM_MISE_VERSION bump")
	}

	guideIn := "# Skill\n\n<!-- guides:start -->\n\nold\n\n<!-- guides:end -->\n"
	guideGot, changed := contextbudget.ReplaceGuideBlock(guideIn, "<!-- guides:start -->\n\nnew\n\n<!-- guides:end -->")
	if !changed || guideGot != "# Skill\n\n<!-- guides:start -->\n\nnew\n\n<!-- guides:end -->\n" {
		t.Fatalf("ReplaceGuideBlock got (%q, %v)", guideGot, changed)
	}
}

func TestSyncGuidesRewritesStaleIndex(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	skillDir := filepath.Join(root, "skills", "demo")
	refsDir := filepath.Join(skillDir, "references")
	if err := os.MkdirAll(refsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	skillPath := filepath.Join(skillDir, "SKILL.md")
	if err := os.WriteFile(skillPath, []byte("---\nname: demo\ndescription: Demo skill.\n---\n\n<!-- guides:start -->\n\nstale\n\n<!-- guides:end -->\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(refsDir, "alpha.md"), []byte("---\nname: alpha\ndescription: Alpha guide.\n---\n\nBody.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := syncGuides(root, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "updated skills/demo/SKILL.md") {
		t.Fatalf("unexpected stdout: %q", out.String())
	}
	got, err := os.ReadFile(skillPath)
	if err != nil {
		t.Fatal(err)
	}
	wantSub := "<!-- guides:start -->\n\n- [alpha](references/alpha.md): Alpha guide.\n\n<!-- guides:end -->"
	if !strings.Contains(string(got), wantSub) {
		t.Fatalf("synced SKILL.md = %q, want %q", string(got), wantSub)
	}
}
