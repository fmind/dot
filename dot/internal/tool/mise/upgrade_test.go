package mise_test

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
	"github.com/fmind/dot/dot/internal/tool/mise"
)

func TestParseOutdated(t *testing.T) {
	t.Parallel()
	raw := []byte(`{
		"dprint": {"bump": "0.67.2", "latest": "0.68.0"},
		"go": {"bump": "", "latest": "1.27.6"},
		"empty": {"bump": " ", "latest": ""},
		"npm:lighthouse": {"bump": "13.6.0", "latest": "13.6.0"},
		"npm:@biomejs/biome": {"bump": "2.0.0", "latest": "2.0.0"},
		"arbitre": {"bump": "3.2.0", "latest": "3.2.0"}
	}`)
	got, err := mise.ParseOutdated(raw, []string{" npm:lighthouse ", ""})
	if err != nil {
		t.Fatalf("ParseOutdated unexpected error: %v", err)
	}
	want := []string{"arbitre@3.2.0", "dprint@0.67.2", "go@1.27.6", "npm:@biomejs/biome@2.0.0"}
	if !slices.Equal(got, want) {
		t.Fatalf("ParseOutdated = %v, want %v", got, want)
	}

	if _, err := mise.ParseOutdated([]byte(`{invalid`), nil); err == nil {
		t.Fatal("expected error for malformed JSON")
	}
	for _, bad := range []string{
		`{"--flag":{"bump":"1.0.0"}}`,
		`{"tool@1":{"bump":"1.0.0"}}`,
		`{"@scope/pkg":{"bump":"1.0.0"}}`,
		`{"npm:@scope/pkg@1.0":{"bump":"1.0.0"}}`,
		`{"npm:@scope":{"bump":"1.0.0"}}`,
		`{"tool":{"bump":"--evil"}}`,
		`{"tool":{"bump":"1.0@2"}}`,
		`{"bad name":{"bump":"1.0.0"}}`,
		"{\"tool\":{\"bump\":\"1.0\\n2\"}}",
	} {
		if _, err := mise.ParseOutdated([]byte(bad), nil); err == nil {
			t.Fatalf("expected error for malicious outdated JSON: %s", bad)
		}
	}
}

func writeProjectMise(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "mise.toml"), []byte("[tools]\ndprint = \"0.67.1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func evalDir(t *testing.T, dir string) string {
	t.Helper()
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return realDir
}

func TestRunUpgradeUpToDate(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeProjectMise(t, dir)
	var out, errBuf bytes.Buffer
	fr := &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if slices.Equal(args, []string{"mise", "outdated", "--bump", "--no-global", "--json"}) {
				return runner.CommandResult{Stdout: `{}`}, nil
			}
			t.Fatalf("unexpected call: %v", args)
			return runner.CommandResult{}, nil
		},
	}
	st := app.New("", true, strings.NewReader(""), &out, &errBuf)
	st.Runner = fr
	if err := mise.RunUpgrade(t.Context(), st, mise.UpgradeOptions{Dir: dir}); err != nil {
		t.Fatalf("RunUpgrade text failed: %v", err)
	}
	if got := strings.TrimSpace(out.String()); got != "all mise tools are up to date" {
		t.Fatalf("stdout = %q, want up-to-date message", got)
	}
	realDir := evalDir(t, dir)
	wantCeiling := filepath.Dir(realDir)
	if got := fr.Calls(); len(got) != 1 || got[0].Opts.Dir != realDir || got[0].Opts.Env["MISE_CEILING_PATHS"] != wantCeiling {
		t.Fatalf("calls = %+v", got)
	}

	out.Reset()
	if err := mise.RunUpgrade(t.Context(), st, mise.UpgradeOptions{Dir: dir, AsJSON: true}); err != nil {
		t.Fatalf("RunUpgrade json failed: %v", err)
	}
	var rep mise.UpgradeReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("unmarshal report: %v (%s)", err, out.String())
	}
	if !rep.UpToDate || rep.DryRun || rep.Dir != dir || len(rep.Specs) != 0 || len(rep.Upgraded) != 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestRunUpgradeDryRunAndExclude(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeProjectMise(t, dir)
	var out, errBuf bytes.Buffer
	fr := &testkit.FakeRunner{
		RunFn: func(_ []string, _ runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: `{"dprint":{"bump":"0.67.2"},"npm:lighthouse":{"bump":"13.6.0"}}`}, nil
		},
	}
	st := app.New("", true, strings.NewReader(""), &out, &errBuf)
	st.Runner = fr
	if err := mise.RunUpgrade(t.Context(), st, mise.UpgradeOptions{
		Dir:     dir,
		Exclude: []string{"npm:lighthouse"},
		DryRun:  true,
	}); err != nil {
		t.Fatalf("RunUpgrade dry-run failed: %v", err)
	}
	if got := strings.TrimSpace(out.String()); got != "would upgrade mise tools: dprint@0.67.2" {
		t.Fatalf("stdout = %q", got)
	}
	realDir := evalDir(t, dir)
	if calls := fr.Calls(); len(calls) != 1 || calls[0].Opts.Dir != realDir {
		t.Fatalf("expected single outdated call in %q, got %+v", realDir, calls)
	}

	out.Reset()
	if err := mise.RunUpgrade(t.Context(), st, mise.UpgradeOptions{
		Dir:     dir,
		Exclude: []string{"npm:lighthouse"},
		DryRun:  true,
		AsJSON:  true,
	}); err != nil {
		t.Fatalf("RunUpgrade dry-run json failed: %v", err)
	}
	var rep mise.UpgradeReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !rep.DryRun || rep.UpToDate || !slices.Equal(rep.Specs, []string{"dprint@0.67.2"}) || len(rep.Upgraded) != 0 {
		t.Fatalf("unexpected dry-run report: %+v", rep)
	}
}

func TestRunUpgradeLocksBeforeInstalling(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeProjectMise(t, dir)
	var out, errBuf bytes.Buffer
	fr := &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[1] == "outdated" {
				return runner.CommandResult{Stdout: `{"lefthook":{"bump":"2.3.4"},"dprint":{"bump":"0.67.2"}}`}, nil
			}
			return runner.CommandResult{}, nil
		},
	}
	st := app.New("", true, strings.NewReader(""), &out, &errBuf)
	st.Runner = fr
	if err := mise.RunUpgrade(t.Context(), st, mise.UpgradeOptions{Dir: dir, AsJSON: true}); err != nil {
		t.Fatalf("RunUpgrade failed: %v", err)
	}
	calls := fr.Calls()
	if len(calls) != 3 {
		t.Fatalf("expected 3 calls, got %d: %+v", len(calls), calls)
	}
	wantSeq := [][]string{
		{"mise", "outdated", "--bump", "--no-global", "--json"},
		{"mise", "lock", "--yes", "dprint@0.67.2", "lefthook@2.3.4"},
		{"mise", "install", "--locked"},
	}
	realDir := evalDir(t, dir)
	wantCeiling := filepath.Dir(realDir)
	for i, want := range wantSeq {
		if !slices.Equal(calls[i].Args, want) || calls[i].Opts.Dir != realDir {
			t.Fatalf("call[%d] = (%v, dir=%q), want (%v, dir=%q)", i, calls[i].Args, calls[i].Opts.Dir, want, realDir)
		}
		if calls[i].Opts.Env["MISE_CEILING_PATHS"] != wantCeiling {
			t.Fatalf("call[%d] MISE_CEILING_PATHS = %q, want %q", i, calls[i].Opts.Env["MISE_CEILING_PATHS"], wantCeiling)
		}
	}
	if calls[2].Opts.Env["MISE_LOCKED"] != "1" {
		t.Fatalf("mise install missing MISE_LOCKED=1: %v", calls[2].Opts.Env)
	}
	var rep mise.UpgradeReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	wantSpecs := []string{"dprint@0.67.2", "lefthook@2.3.4"}
	if rep.DryRun || rep.UpToDate || !slices.Equal(rep.Specs, wantSpecs) || !slices.Equal(rep.Upgraded, wantSpecs) {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestRunUpgradePropagatesFailures(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		failCmd string
		wantErr string
	}{
		{name: "outdated failure", failCmd: "outdated", wantErr: "outdated"},
		{name: "lock failure", failCmd: "lock", wantErr: "lock"},
		{name: "install failure", failCmd: "install", wantErr: "install"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var out, errBuf bytes.Buffer
			fr := &testkit.FakeRunner{
				RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
					if args[1] == tc.failCmd {
						return runner.CommandResult{ReturnCode: 1, Stderr: "boom on " + tc.failCmd + "\n"}, nil
					}
					if args[1] == "outdated" {
						return runner.CommandResult{Stdout: `{"dprint":{"bump":"0.67.2"}}`}, nil
					}
					return runner.CommandResult{}, nil
				},
			}
			dir := t.TempDir()
			writeProjectMise(t, dir)
			st := app.New("", true, strings.NewReader(""), &out, &errBuf)
			st.Runner = fr
			err := mise.RunUpgrade(t.Context(), st, mise.UpgradeOptions{Dir: dir})
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) || !strings.Contains(err.Error(), "boom on "+tc.failCmd) {
				t.Fatalf("err = %v, want substring %q and stderr", err, tc.wantErr)
			}
		})
	}
}

func TestRunUpgradeRequiresMiseTomlInDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var out, errBuf bytes.Buffer
	fr := &testkit.FakeRunner{}
	st := app.New("", true, strings.NewReader(""), &out, &errBuf)
	st.Runner = fr
	if err := mise.RunUpgrade(t.Context(), st, mise.UpgradeOptions{Dir: dir}); err == nil || !strings.Contains(err.Error(), "mise.toml") {
		t.Fatalf("expected missing mise.toml error, got %v", err)
	}
	if len(fr.Calls()) != 0 {
		t.Fatalf("expected no mise calls when mise.toml is absent, got %+v", fr.Calls())
	}
}

func TestRunUpgradeRequiresMiseBinary(t *testing.T) {
	t.Parallel()
	var out, errBuf bytes.Buffer
	fr := &testkit.FakeRunner{Bins: map[string]string{}}
	st := app.New("", true, strings.NewReader(""), &out, &errBuf)
	st.Runner = fr
	if err := mise.RunUpgrade(t.Context(), st, mise.UpgradeOptions{}); err == nil || !strings.Contains(err.Error(), "mise") {
		t.Fatalf("expected missing mise error, got %v", err)
	}
}

func TestRunUpgradeRollsBackOnInstallFailure(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	tomlPath := filepath.Join(dir, "mise.toml")
	lockPath := filepath.Join(dir, "mise.lock")
	origToml := "[tools]\ndprint = \"0.67.1\"\n"
	origLock := "[[tools.dprint]]\nversion = \"0.67.1\"\n"
	if err := os.WriteFile(tomlPath, []byte(origToml), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lockPath, []byte(origLock), 0o600); err != nil {
		t.Fatal(err)
	}

	locksDir := filepath.Join(dir, ".mise", "locks", "pkg")
	if err := os.MkdirAll(locksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	origSidecar := filepath.Join(locksDir, "uv.lock")
	origSidecarContent := "version = 1\n"
	if err := os.WriteFile(origSidecar, []byte(origSidecarContent), 0o600); err != nil {
		t.Fatal(err)
	}
	extraSidecar := filepath.Join(dir, ".mise", "locks", "newpkg", "uv.lock")

	var out, errBuf bytes.Buffer
	fr := &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			switch args[1] {
			case "outdated":
				return runner.CommandResult{Stdout: `{"dprint":{"bump":"0.67.2"}}`}, nil
			case "lock":
				_ = os.WriteFile(tomlPath, []byte("[tools]\ndprint = \"0.67.2\"\n"), 0o600)
				_ = os.WriteFile(lockPath, []byte("[[tools.dprint]]\nversion = \"0.67.2\"\n"), 0o600)
				_ = os.WriteFile(origSidecar, []byte("version = 2\n"), 0o600)
				_ = os.MkdirAll(filepath.Dir(extraSidecar), 0o755)
				_ = os.WriteFile(extraSidecar, []byte("added\n"), 0o600)
				return runner.CommandResult{}, nil
			case "install":
				return runner.CommandResult{ReturnCode: 1, Stderr: "checksum mismatch"}, nil
			default:
				return runner.CommandResult{}, nil
			}
		},
	}
	st := app.New("", true, strings.NewReader(""), &out, &errBuf)
	st.Runner = fr
	err := mise.RunUpgrade(t.Context(), st, mise.UpgradeOptions{Dir: dir})
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected install failure, got %v", err)
	}
	gotToml, _ := os.ReadFile(tomlPath)
	gotLock, _ := os.ReadFile(lockPath)
	gotSidecar, _ := os.ReadFile(origSidecar)
	if string(gotToml) != origToml || string(gotLock) != origLock {
		t.Fatalf("expected rollback of mise.toml/mise.lock, got toml=%q lock=%q", gotToml, gotLock)
	}
	if string(gotSidecar) != origSidecarContent {
		t.Fatalf("expected rollback of .mise/locks/pkg/uv.lock, got %q", gotSidecar)
	}
	if _, statErr := os.Stat(extraSidecar); !os.IsNotExist(statErr) {
		t.Fatalf("expected added sidecar removed on rollback, statErr=%v", statErr)
	}
}

func TestRunUpgradeLockDirSymlinkAndLinkedRepo(t *testing.T) {
	t.Parallel()
	// (a) Symlink inside .mise/locks fails closed before invoking mise lock and stays untouched.
	base := t.TempDir()
	realTarget := filepath.Join(base, "outside.lock")
	if err := os.WriteFile(realTarget, []byte("keep\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	repoSym := filepath.Join(base, "repo-sym")
	locksSymDir := filepath.Join(repoSym, ".mise", "locks", "pkg")
	if err := os.MkdirAll(locksSymDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeProjectMise(t, repoSym)
	linkPath := filepath.Join(locksSymDir, "uv.lock")
	if err := os.Symlink(realTarget, linkPath); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	fr := &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[1] == "outdated" {
				return runner.CommandResult{Stdout: `{"dprint":{"bump":"0.67.2"}}`}, nil
			}
			t.Fatalf("unexpected command after symlink failure: %v", args)
			return runner.CommandResult{}, nil
		},
	}
	st := app.New("", true, strings.NewReader(""), &out, &errBuf)
	st.Runner = fr
	if err := mise.RunUpgrade(t.Context(), st, mise.UpgradeOptions{Dir: repoSym}); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected symlink error for .mise/locks entry, got %v", err)
	}
	if _, lerr := os.Lstat(linkPath); lerr != nil {
		t.Fatalf("expected symlink untouched, got %v", lerr)
	}

	// (b) Cross-parent symlinked repo --dir resolves physical Dir/MISE_CEILING_PATHS and rolls back cleanly.
	parentA := filepath.Join(base, "parent-a")
	parentB := filepath.Join(base, "parent-b")
	if err := os.MkdirAll(parentA, 0o755); err != nil {
		t.Fatal(err)
	}
	realRepo := filepath.Join(parentB, "real-repo")
	realLocks := filepath.Join(realRepo, ".mise", "locks", "pkg")
	if err := os.MkdirAll(realLocks, 0o755); err != nil {
		t.Fatal(err)
	}
	origToml := "[tools]\ndprint = \"0.67.1\"\n"
	origSidecar := "version = 1\n"
	if err := os.WriteFile(filepath.Join(realRepo, "mise.toml"), []byte(origToml), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realLocks, "uv.lock"), []byte(origSidecar), 0o600); err != nil {
		t.Fatal(err)
	}
	linkedRepo := filepath.Join(parentA, "linked-repo")
	if err := os.Symlink(realRepo, linkedRepo); err != nil {
		t.Fatal(err)
	}
	realRepoResolved, err := filepath.EvalSymlinks(realRepo)
	if err != nil {
		t.Fatal(err)
	}
	wantCeiling := filepath.Dir(realRepoResolved)
	frLink := &testkit.FakeRunner{
		RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
			if opts.Dir != realRepoResolved {
				t.Fatalf("%v Dir = %q, want physical %q", args, opts.Dir, realRepoResolved)
			}
			if opts.Env["MISE_CEILING_PATHS"] != wantCeiling {
				t.Fatalf("%v MISE_CEILING_PATHS = %q, want physical parent %q (not %q)", args, opts.Env["MISE_CEILING_PATHS"], wantCeiling, parentA)
			}
			switch args[1] {
			case "outdated":
				return runner.CommandResult{Stdout: `{"dprint":{"bump":"0.67.2"}}`}, nil
			case "lock":
				_ = os.WriteFile(filepath.Join(realLocks, "uv.lock"), []byte("version = 2\n"), 0o600)
				return runner.CommandResult{}, nil
			case "install":
				return runner.CommandResult{ReturnCode: 1, Stderr: "boom"}, nil
			default:
				return runner.CommandResult{}, nil
			}
		},
	}
	st.Runner = frLink
	err = mise.RunUpgrade(t.Context(), st, mise.UpgradeOptions{Dir: linkedRepo})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected install failure through linked repo, got %v", err)
	}
	gotSidecar, _ := os.ReadFile(filepath.Join(realLocks, "uv.lock"))
	if string(gotSidecar) != origSidecar {
		t.Fatalf("expected sidecar rolled back through linked repo, got %q", gotSidecar)
	}
}
