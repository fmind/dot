package repocheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckTyTOMLPySpecAndSecureTaskFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ty.toml"), []byte("[analysis]\nrespect-type-ignore-comments = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".mise", "tasks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".mise", "tasks", "secure.sh"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	rootFS, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rootFS.Close() }()

	var res RepoResult
	checkTyTOML(rootFS, &res)
	if len(res.Drifts) != 1 || !strings.Contains(res.Drifts[0], "respect-type-ignore-comments = false") {
		t.Fatalf("unexpected ty.toml drifts: %+v", res.Drifts)
	}
	if !hasMiseSecureTaskFile(rootFS) {
		t.Fatal("expected .mise/tasks/secure.sh to be recognized")
	}

	var specRes RepoResult
	checkPySpec("~=3.14.2", "3.14", "", &specRes)
	if len(specRes.Drifts) != 1 {
		t.Fatalf("expected drift for ~=3.14.2 vs 3.14, got %+v", specRes.Drifts)
	}
	var gtRes RepoResult
	checkPySpec(">3.14", "3.14", "", &gtRes)
	if len(gtRes.Warnings) != 1 {
		t.Fatalf("expected warning for >3.14 vs 3.14, got %+v", gtRes.Warnings)
	}
	var wildRes RepoResult
	checkPySpec("==3.*", "3.15", "", &wildRes)
	if len(wildRes.Drifts) != 0 || len(wildRes.Warnings) != 0 {
		t.Fatalf("expected wildcard ==3.* to match 3.15 cleanly, got %+v", wildRes)
	}

	if hasActiveMiseUpgradeBad([]byte("# mise upgrade --bump\n[tasks.upgrade]\nrun = \"mise lock\"\n")) {
		t.Fatal("commented mise upgrade --bump should not be flagged")
	}
	if !hasActiveMiseUpgradeBad([]byte("[tasks.upgrade]\nrun = \"mise upgrade --bump\"\n")) {
		t.Fatal("active mise upgrade --bump should be flagged")
	}
	if FindDotCLIDependency("run = \"dot --config=foo.yaml status\"\n", false) == "" {
		t.Fatal("dot --config=foo.yaml status should be detected")
	}

	subDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(subDir, "sub", "tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "sub", "tools", "govulncheck.mod"), []byte("module x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	subRoot, err := os.OpenRoot(subDir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = subRoot.Close() }()
	for _, tc := range []struct {
		name      string
		pattern   string
		wantDrift bool
	}{
		{"wrong_kind", `pnpm:tools/.*\.mod$`, true},
		{"anchored_root_misses_sub", `gomod:^tools/.*\.mod$`, true},
		{"unanchored_matches_sub", `gomod:tools/.*\.mod$`, false},
		{"anchored_sub_matches", `gomod:^sub/tools/.*\.mod$`, false},
	} {
		trivyBody := "scan:\n  file-patterns:\n    - '" + tc.pattern + "'\nvulnerability:\n  ignore-unfixed: true\n"
		if err := os.WriteFile(filepath.Join(subDir, "trivy.yaml"), []byte(trivyBody), 0o600); err != nil {
			t.Fatal(err)
		}
		var tr RepoResult
		checkTrivyAlignment(subRoot, []string{"sub"}, false, &tr)
		if (len(tr.Drifts) > 0) != tc.wantDrift {
			t.Fatalf("checkTrivyAlignment(%s) drifts=%v, wantDrift=%v", tc.name, tr.Drifts, tc.wantDrift)
		}
	}

	gciDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(gciDir, ".golangci.yml"), []byte("version: \"1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gciRoot, err := os.OpenRoot(gciDir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gciRoot.Close() }()
	var gciRes RepoResult
	checkGolangciFile(gciRoot, ".golangci.yml", &gciRes)
	if len(gciRes.Drifts) != 1 || !strings.Contains(gciRes.Drifts[0], `version "1" != "2"`) {
		t.Fatalf("unexpected golangci drifts: %+v", gciRes.Drifts)
	}
}
