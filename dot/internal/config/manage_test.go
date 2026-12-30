package config_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
)

func TestDiscoverProfilePaths(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"dot.yaml", "dot..yaml", "dot.zeta.yaml", "dot.alpha.yaml", "other.yaml", "dot.readme.txt"} {
		if err := os.WriteFile(filepath.Join(cfgDir, name), []byte(""), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(cfgDir, "dot.dir.yaml"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, err := config.DiscoverProfilePaths(home)
	if err != nil {
		t.Fatalf("DiscoverProfilePaths: %v", err)
	}
	want := []string{
		filepath.Join(cfgDir, "dot.alpha.yaml"),
		filepath.Join(cfgDir, "dot.zeta.yaml"),
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("DiscoverProfilePaths mismatch (-want +got):\n%s", diff)
	}
}

func TestRunCheckDefaultsProfilesAndExplicit(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	var out bytes.Buffer

	// No dot.yaml and no profiles -> defaults pass.
	err := config.RunCheck(config.CheckOptions{Home: home, Stdout: &out, ColorMode: report.ColorNever, AsJSON: true})
	if err != nil {
		t.Fatalf("defaults check failed: %v", err)
	}
	var rep struct {
		Mode   string `json:"mode"`
		Passed bool   `json:"passed"`
		Files  []struct {
			Path   string `json:"path"`
			Status string `json:"status"`
			Error  string `json:"error"`
		} `json:"files"`
	}
	if uerr := json.Unmarshal(out.Bytes(), &rep); uerr != nil || rep.Mode != "check" || !rep.Passed || len(rep.Files) != 1 || rep.Files[0].Status != "defaults" {
		t.Fatalf("unexpected defaults check JSON: err=%v raw=%s", uerr, out.String())
	}

	// Add valid dot.yaml and invalid dot.client.yaml profile.
	cfgDir := filepath.Join(home, ".config")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "dot.yaml"), []byte("pull:\n  directories: [~/fmind]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "dot.client.yaml"), []byte("unknown_key: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	out.Reset()
	err = config.RunCheck(config.CheckOptions{Home: home, Stdout: &out, ColorMode: report.ColorNever, AsJSON: true, Quiet: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	rep.Files = nil
	if uerr := json.Unmarshal(out.Bytes(), &rep); uerr != nil || rep.Passed || len(rep.Files) != 1 || rep.Files[0].Status != "error" || !strings.Contains(rep.Files[0].Path, "dot.client.yaml") {
		t.Fatalf("unexpected quiet profile check JSON: err=%v raw=%s", uerr, out.String())
	}

	// Explicit missing file fails closed.
	out.Reset()
	missing := filepath.Join(home, "missing.yaml")
	err = config.RunCheck(config.CheckOptions{Home: home, ConfigArg: missing, Explicit: true, Stdout: &out, ColorMode: report.ColorNever})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1) for missing explicit file, got %v", err)
	}
	if !strings.Contains(out.String(), "missing.yaml") {
		t.Fatalf("expected missing.yaml in text output, got %q", out.String())
	}
}

func TestRunInitStarterYAMLAndConflictGuards(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	var out bytes.Buffer

	// StarterYAML itself must validate cleanly with LoadInHome.
	starterFile := filepath.Join(home, "starter.yaml")
	if err := os.WriteFile(starterFile, []byte(config.StarterYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := config.LoadInHome(starterFile, home)
	if err != nil {
		t.Fatalf("StarterYAML failed validation: %v", err)
	}
	if diff := cmp.Diff(config.Default(), res.Config); diff != "" {
		t.Fatalf("StarterYAML differs from config.Default() (-default +starter):\n%s", diff)
	}

	// Dry-run writes preview without creating ~/.config/dot.yaml.
	target := filepath.Join(home, ".config", "dot.yaml")
	if err := config.RunInit(config.InitOptions{Home: home, Stdout: &out, ColorMode: report.ColorNever, DryRun: true, AsJSON: true}); err != nil {
		t.Fatalf("dry-run init failed: %v", err)
	}
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dry-run created config file: %v", err)
	}
	var initDoc struct {
		Mode        string `json:"mode"`
		Path        string `json:"path"`
		Created     bool   `json:"created"`
		Overwritten bool   `json:"overwritten"`
		Content     string `json:"content"`
	}
	if err := json.Unmarshal(out.Bytes(), &initDoc); err != nil || initDoc.Mode != "dry_run" || initDoc.Created || initDoc.Overwritten || initDoc.Content != config.StarterYAML {
		t.Fatalf("unexpected dry-run JSON: err=%v raw=%s", err, out.String())
	}

	// Create config with 0600 permissions.
	out.Reset()
	if err := config.RunInit(config.InitOptions{Home: home, Stdout: &out, ColorMode: report.ColorNever, AsJSON: true}); err != nil {
		t.Fatalf("init create failed: %v", err)
	}
	info, err := os.Stat(target)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("created file stat=(%v, %v), want mode 0600", info, err)
	}
	if err := json.Unmarshal(out.Bytes(), &initDoc); err != nil || initDoc.Mode != "apply" || !initDoc.Created || initDoc.Overwritten {
		t.Fatalf("unexpected create JSON: err=%v raw=%s", err, out.String())
	}

	// Without --force, existing file returns conflict CodedError.
	out.Reset()
	err = config.RunInit(config.InitOptions{Home: home, Stdout: &out, ColorMode: report.ColorNever})
	if ce, ok := errors.AsType[*errs.CodedError](err); !ok || ce.Code != "conflict" {
		t.Fatalf("expected conflict CodedError, got %T: %v", err, err)
	}

	// With --force, existing file is overwritten cleanly.
	out.Reset()
	if err := config.RunInit(config.InitOptions{Home: home, Stdout: &out, ColorMode: report.ColorNever, Force: true, AsJSON: true}); err != nil {
		t.Fatalf("init --force failed: %v", err)
	}
	if err := json.Unmarshal(out.Bytes(), &initDoc); err != nil || initDoc.Mode != "apply" || initDoc.Created || !initDoc.Overwritten {
		t.Fatalf("unexpected overwrite JSON: err=%v raw=%s", err, out.String())
	}
}
