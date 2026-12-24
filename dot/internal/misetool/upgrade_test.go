package misetool_test

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/misetool"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestParseOutdated(t *testing.T) {
	t.Parallel()
	raw := []byte(`{
		"dprint": {"bump": "0.67.2", "latest": "0.68.0"},
		"go": {"bump": "", "latest": "1.27.6"},
		"empty": {"bump": " ", "latest": ""},
		"npm:lighthouse": {"bump": "13.6.0", "latest": "13.6.0"},
		"arbitre": {"bump": "3.2.0", "latest": "3.2.0"}
	}`)
	got, err := misetool.ParseOutdated(raw, []string{" npm:lighthouse ", ""})
	if err != nil {
		t.Fatalf("ParseOutdated unexpected error: %v", err)
	}
	want := []string{"arbitre@3.2.0", "dprint@0.67.2", "go@1.27.6"}
	if !slices.Equal(got, want) {
		t.Fatalf("ParseOutdated = %v, want %v", got, want)
	}

	if _, err := misetool.ParseOutdated([]byte(`{invalid`), nil); err == nil {
		t.Fatal("expected error for malformed JSON")
	}
}

func TestRunUpgradeUpToDate(t *testing.T) {
	t.Parallel()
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
	st := dotcli.New("", true, strings.NewReader(""), &out, &errBuf)
	st.Runner = fr
	if err := misetool.RunUpgrade(t.Context(), st, misetool.UpgradeOptions{Dir: "/proj"}); err != nil {
		t.Fatalf("RunUpgrade text failed: %v", err)
	}
	if got := strings.TrimSpace(out.String()); got != "all mise tools are up to date" {
		t.Fatalf("stdout = %q, want up-to-date message", got)
	}
	if got := fr.Calls(); len(got) != 1 || got[0].Opts.Dir != "/proj" {
		t.Fatalf("calls = %+v", got)
	}

	out.Reset()
	if err := misetool.RunUpgrade(t.Context(), st, misetool.UpgradeOptions{Dir: "/proj", AsJSON: true}); err != nil {
		t.Fatalf("RunUpgrade json failed: %v", err)
	}
	var rep misetool.UpgradeReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("unmarshal report: %v (%s)", err, out.String())
	}
	if !rep.UpToDate || rep.DryRun || rep.Dir != "/proj" || len(rep.Specs) != 0 || len(rep.Upgraded) != 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestRunUpgradeDryRunAndExclude(t *testing.T) {
	t.Parallel()
	var out, errBuf bytes.Buffer
	fr := &testkit.FakeRunner{
		RunFn: func(_ []string, _ runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: `{"dprint":{"bump":"0.67.2"},"npm:lighthouse":{"bump":"13.6.0"}}`}, nil
		},
	}
	st := dotcli.New("", true, strings.NewReader(""), &out, &errBuf)
	st.Runner = fr
	if err := misetool.RunUpgrade(t.Context(), st, misetool.UpgradeOptions{
		Exclude: []string{"npm:lighthouse"},
		DryRun:  true,
	}); err != nil {
		t.Fatalf("RunUpgrade dry-run failed: %v", err)
	}
	if got := strings.TrimSpace(out.String()); got != "would upgrade mise tools: dprint@0.67.2" {
		t.Fatalf("stdout = %q", got)
	}
	if calls := fr.Calls(); len(calls) != 1 || calls[0].Opts.Dir != "." {
		t.Fatalf("expected single outdated call in '.', got %+v", calls)
	}

	out.Reset()
	if err := misetool.RunUpgrade(t.Context(), st, misetool.UpgradeOptions{
		Exclude: []string{"npm:lighthouse"},
		DryRun:  true,
		AsJSON:  true,
	}); err != nil {
		t.Fatalf("RunUpgrade dry-run json failed: %v", err)
	}
	var rep misetool.UpgradeReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !rep.DryRun || rep.UpToDate || !slices.Equal(rep.Specs, []string{"dprint@0.67.2"}) || len(rep.Upgraded) != 0 {
		t.Fatalf("unexpected dry-run report: %+v", rep)
	}
}

func TestRunUpgradeLocksBeforeInstalling(t *testing.T) {
	t.Parallel()
	var out, errBuf bytes.Buffer
	fr := &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[1] == "outdated" {
				return runner.CommandResult{Stdout: `{"lefthook":{"bump":"2.3.4"},"dprint":{"bump":"0.67.2"}}`}, nil
			}
			return runner.CommandResult{}, nil
		},
	}
	st := dotcli.New("", true, strings.NewReader(""), &out, &errBuf)
	st.Runner = fr
	if err := misetool.RunUpgrade(t.Context(), st, misetool.UpgradeOptions{Dir: "/repo", AsJSON: true}); err != nil {
		t.Fatalf("RunUpgrade failed: %v", err)
	}
	calls := fr.Calls()
	if len(calls) != 3 {
		t.Fatalf("expected 3 calls, got %d: %+v", len(calls), calls)
	}
	wantSeq := [][]string{
		{"mise", "outdated", "--bump", "--no-global", "--json"},
		{"mise", "lock", "--yes", "dprint@0.67.2", "lefthook@2.3.4"},
		{"mise", "install"},
	}
	for i, want := range wantSeq {
		if !slices.Equal(calls[i].Args, want) || calls[i].Opts.Dir != "/repo" {
			t.Fatalf("call[%d] = (%v, dir=%q), want (%v, dir=/repo)", i, calls[i].Args, calls[i].Opts.Dir, want)
		}
	}
	var rep misetool.UpgradeReport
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
			st := dotcli.New("", true, strings.NewReader(""), &out, &errBuf)
			st.Runner = fr
			err := misetool.RunUpgrade(t.Context(), st, misetool.UpgradeOptions{})
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) || !strings.Contains(err.Error(), "boom on "+tc.failCmd) {
				t.Fatalf("err = %v, want substring %q and stderr", err, tc.wantErr)
			}
		})
	}
}

func TestRunUpgradeRequiresMiseBinary(t *testing.T) {
	t.Parallel()
	var out, errBuf bytes.Buffer
	fr := &testkit.FakeRunner{Bins: map[string]string{}}
	st := dotcli.New("", true, strings.NewReader(""), &out, &errBuf)
	st.Runner = fr
	if err := misetool.RunUpgrade(t.Context(), st, misetool.UpgradeOptions{}); err == nil || !strings.Contains(err.Error(), "mise") {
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

	var out, errBuf bytes.Buffer
	fr := &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			switch args[1] {
			case "outdated":
				return runner.CommandResult{Stdout: `{"dprint":{"bump":"0.67.2"}}`}, nil
			case "lock":
				_ = os.WriteFile(tomlPath, []byte("[tools]\ndprint = \"0.67.2\"\n"), 0o600)
				_ = os.WriteFile(lockPath, []byte("[[tools.dprint]]\nversion = \"0.67.2\"\n"), 0o600)
				return runner.CommandResult{}, nil
			case "install":
				return runner.CommandResult{ReturnCode: 1, Stderr: "checksum mismatch"}, nil
			default:
				return runner.CommandResult{}, nil
			}
		},
	}
	st := dotcli.New("", true, strings.NewReader(""), &out, &errBuf)
	st.Runner = fr
	err := misetool.RunUpgrade(t.Context(), st, misetool.UpgradeOptions{Dir: dir})
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected install failure, got %v", err)
	}
	gotToml, _ := os.ReadFile(tomlPath)
	gotLock, _ := os.ReadFile(lockPath)
	if string(gotToml) != origToml || string(gotLock) != origLock {
		t.Fatalf("expected rollback of mise.toml/mise.lock, got toml=%q lock=%q", gotToml, gotLock)
	}
}
