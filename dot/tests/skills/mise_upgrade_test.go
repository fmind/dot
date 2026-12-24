package skills_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func fakeMiseEnv(tb testing.TB, logPath, mode string) []string {
	tb.Helper()
	binDir := tb.TempDir()
	script := `#!/bin/sh
set -eu
echo "$PWD|$*" >> "$FAKE_MISE_LOG"
case "${1:-}" in
  outdated)
    if [ "${FAKE_MISE_MODE:-ok}" = "fail-outdated" ]; then
      echo "outdated error" >&2
      exit 1
    fi
    if [ "${FAKE_MISE_MODE:-ok}" = "empty" ]; then
      echo '{}'
      exit 0
    fi
    echo '{"dprint":{"bump":"0.67.2","latest":"0.68.0"},"npm:lighthouse":{"bump":"13.6.0"}}'
    ;;
  lock)
    if [ "${FAKE_MISE_MODE:-ok}" = "fail-lock" ]; then
      echo "lock error" >&2
      exit 1
    fi
    ;;
  install)
    if [ "${FAKE_MISE_MODE:-ok}" = "fail-install" ]; then
      echo "install error" >&2
      exit 1
    fi
    ;;
  *)
    echo "unexpected mise args: $*" >&2
    exit 9
    ;;
esac
`
	testkit.WriteExecutable(tb, filepath.Join(binDir, "mise"), script, 0o700)
	env := testkit.BaseEnv(tb, tb.TempDir(), "FAKE_MISE_LOG="+logPath, "FAKE_MISE_MODE="+mode)
	return testkit.PrependPath(env, binDir)
}

func readLogLines(tb testing.TB, path string) []string {
	tb.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("read log %s: %v", path, err)
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "\n")
}

func TestMiseUpgradeLockBeforeInstallAndExclude(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "mise.log")
	env := fakeMiseEnv(t, logPath, "ok")

	res := testkit.Run(t, testkit.RunOpts{Env: env},
		testkit.DotBinary(t), "tool", "mise", "upgrade", "--dir", dir, "--exclude", "npm:lighthouse", "--json")
	if res.ExitCode != 0 {
		t.Fatalf("exit=%d stderr=%s stdout=%s", res.ExitCode, res.Stderr, res.Stdout)
	}
	var rep struct {
		Dir      string   `json:"dir"`
		Specs    []string `json:"specs"`
		Upgraded []string `json:"upgraded"`
		DryRun   bool     `json:"dry_run"`
		UpToDate bool     `json:"up_to_date"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &rep); err != nil {
		t.Fatalf("unmarshal: %v (%s)", err, res.Stdout)
	}
	if rep.Dir != dir || rep.DryRun || rep.UpToDate || !slices.Equal(rep.Specs, []string{"dprint@0.67.2"}) || !slices.Equal(rep.Upgraded, []string{"dprint@0.67.2"}) {
		t.Fatalf("unexpected report: %+v", rep)
	}
	lines := readLogLines(t, logPath)
	want := []string{
		dir + "|outdated --bump --no-global --json",
		dir + "|lock --yes dprint@0.67.2",
		dir + "|install",
	}
	if !slices.Equal(lines, want) {
		t.Fatalf("mise call sequence = %v, want %v", lines, want)
	}
}

func TestMiseUpgradeDryRunAndFailure(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "mise-dry.log")
	env := fakeMiseEnv(t, logPath, "ok")

	dry := testkit.Run(t, testkit.RunOpts{Env: env},
		testkit.DotBinary(t), "tool", "mise", "upgrade", "--dir", dir, "--dry-run")
	if dry.ExitCode != 0 || !strings.Contains(dry.Stdout, "dprint@0.67.2") || !strings.Contains(dry.Stdout, "npm:lighthouse@13.6.0") {
		t.Fatalf("dry-run = %+v", dry)
	}
	if lines := readLogLines(t, logPath); len(lines) != 1 {
		t.Fatalf("dry-run should only run outdated, got %v", lines)
	}

	failLog := filepath.Join(t.TempDir(), "mise-fail.log")
	failEnv := fakeMiseEnv(t, failLog, "fail-lock")
	bad := testkit.Run(t, testkit.RunOpts{Env: failEnv},
		testkit.DotBinary(t), "tool", "mise", "upgrade", "--dir", dir, "--json")
	if bad.ExitCode != 1 || bad.Stdout != "" || !strings.Contains(bad.Stderr, `"error_code"`) || !strings.Contains(bad.Stderr, "lock error") {
		t.Fatalf("fail-lock = %+v", bad)
	}
}
