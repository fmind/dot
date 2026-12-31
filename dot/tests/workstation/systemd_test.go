package workstation_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestAntigravityDaemonUpdateHelper(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" {
		t.Skip("compares /proc/<pid>/exe on Linux")
	}
	root := testkit.RepoRoot(t)
	helper := filepath.Join(root, "dot_local/libexec/systemd/executable_antigravity-cli-daemon-update")
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home with spaces")
	agy := filepath.Join(home, ".local/share/mise/installs/agy/1.0.0/agy")
	shellBin, ok := testkit.NativeBinary("dash")
	if !ok {
		shellBin, ok = testkit.NativeBinary("bash")
	}
	if !ok {
		shellBin = "/bin/sh"
	}
	resolved, err := filepath.EvalSymlinks(shellBin)
	if err != nil {
		resolved = shellBin
	}
	shellBytes, err := os.ReadFile(resolved)
	if err != nil {
		t.Fatal(err)
	}
	testkit.WriteExecutable(t, agy, string(shellBytes), 0o755)

	fakeBin := filepath.Join(tmp, "bin")
	restarts := filepath.Join(tmp, "restarts.log")
	systemctl := "#!/bin/sh\n" +
		"if [ \"$2\" = \"show\" ]; then\n" +
		"  printf \"%s\\n\" \"${FAKE_MAIN_PID}\"\n" +
		"  exit 0\n" +
		"fi\n" +
		"printf \"%s\\n\" \"$*\" >> \"${RESTART_LOG}\"\n"
	testkit.WriteExecutable(t, filepath.Join(fakeBin, "systemctl"), systemctl, 0o755)
	fakeMise := "#!/bin/sh\n" +
		"if [ \"$1\" = \"-C\" ] && [ \"$2\" = \"${HOME}\" ] && [ \"$3\" = \"which\" ] && [ \"$4\" = \"agy\" ]; then\n" +
		"  printf '%s\\n' \"${FAKE_AGY_BIN}\"\n" +
		"  exit 0\n" +
		"fi\n" +
		"exit 1\n"
	testkit.WriteExecutable(t, filepath.Join(home, ".local/bin/mise"), fakeMise, 0o755)

	runHelper := func(mainPID, agyPath, serverStatus string, statusExit int) testkit.Result {
		t.Helper()
		return testkit.Run(t, testkit.RunOpts{
			Env: []string{
				"HOME=" + home,
				"PATH=" + fakeBin + string(os.PathListSeparator) + "/usr/bin:/bin",
				"FAKE_MAIN_PID=" + mainPID,
				"FAKE_AGY_BIN=" + agyPath,
				"RESTART_LOG=" + restarts,
				"FAKE_SERVER_STATUS=" + serverStatus,
				"FAKE_STATUS_EXIT=" + strconv.Itoa(statusExit),
			},
			Timeout: 10 * time.Second,
		}, "/bin/sh", helper)
	}

	if res := runHelper("0", agy, "", 0); res.ExitCode != 0 {
		t.Fatalf("pid 0 exit %d: %s", res.ExitCode, res.Stderr)
	}
	if _, err := os.Stat(restarts); err == nil {
		t.Fatal("unexpected restart for pid 0")
	}
	if res := runHelper("bad", agy, "", 0); res.ExitCode != 0 {
		t.Fatalf("non-numeric pid exit %d: %s", res.ExitCode, res.Stderr)
	}
	if _, err := os.Stat(restarts); err == nil {
		t.Fatal("unexpected restart for non-numeric pid")
	}

	proc := exec.CommandContext(t.Context(), agy, "-c", "sleep 30")
	if err := proc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = proc.Process.Kill()
		_ = proc.Wait()
	})

	if res := runHelper(strconv.Itoa(proc.Process.Pid), agy, "", 0); res.ExitCode != 0 {
		t.Fatalf("current binary exit %d: %s", res.ExitCode, res.Stderr)
	}
	if _, err := os.Stat(restarts); err == nil {
		t.Fatal("unexpected restart when running current binary")
	}

	upgradedAgy := filepath.Join(home, ".local/share/mise/installs/agy/2.0.0/agy")
	newAgy := "#!/bin/sh\n" +
		"if [ \"$1\" = \"server\" ] && [ \"$2\" = \"status\" ]; then\n" +
		"  printf \"%s\\n\" \"${FAKE_SERVER_STATUS}\"\n" +
		"  exit \"${FAKE_STATUS_EXIT:-0}\"\n" +
		"fi\n" +
		"exit 1\n"
	testkit.WriteExecutable(t, upgradedAgy, newAgy, 0o755)

	for _, tc := range []struct {
		status string
		exit   int
	}{
		{"Status: running\nActive turns: 2\n", 0},
		{"Active turns: 0\n", 1},
		{"Status: unknown\n", 0},
	} {
		if res := runHelper(strconv.Itoa(proc.Process.Pid), upgradedAgy, tc.status, tc.exit); res.ExitCode != 0 {
			t.Fatalf("defer case exit %d: %s", res.ExitCode, res.Stderr)
		}
		if _, err := os.Stat(restarts); err == nil {
			t.Fatalf("expected restart deferred for status=%q exit=%d", tc.status, tc.exit)
		}
	}

	for _, status := range []string{"Status: not running\n", "Status: running\nActive turns: 0\n"} {
		_ = os.Remove(restarts)
		if res := runHelper(strconv.Itoa(proc.Process.Pid), upgradedAgy, status, 0); res.ExitCode != 0 {
			t.Fatalf("restart case exit %d: %s", res.ExitCode, res.Stderr)
		}
		data, err := os.ReadFile(restarts)
		if err != nil {
			t.Fatalf("expected restart log for status=%q: %v", status, err)
		}
		if strings.TrimSpace(string(data)) != "--user try-restart antigravity-cli-daemon.service" {
			t.Fatalf("unexpected restart command: %q", string(data))
		}
	}
}
