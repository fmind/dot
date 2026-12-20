package sync_test

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/sync"
)

func TestSystemdReloadHookRecoversAfterBareApplyAndUnitUpdate(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	home := filepath.Join(root, "home with spaces")
	units := filepath.Join(home, ".config", "systemd", "user")
	if err := os.MkdirAll(filepath.Join(units, "antigravity-cli-daemon.service.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"antigravity-cli-daemon.service.d/path.conf",
		"antigravity-cli-daemon-update.timer",
		"antigravity-cli-daemon-update.service",
	} {
		if err := os.WriteFile(filepath.Join(units, rel), []byte("[Unit]\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fakeBin := filepath.Join(root, "bin")
	if err := os.MkdirAll(fakeBin, 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(root, "systemctl.log")
	systemctl := filepath.Join(fakeBin, "systemctl")
	script := "#!/bin/sh\n" +
		"printf \"%s\\n\" \"$*\" >> \"${SYSTEMCTL_LOG}\"\n" +
		"if [ \"$2\" = \"show-environment\" ] && [ \"${NO_MANAGER:-0}\" = \"1\" ]; then exit 1; fi\n" +
		"if [ \"$2\" = \"is-active\" ]; then [ \"${DAEMON_ACTIVE:-0}\" = \"1\" ] && exit 0; exit 3; fi\n" +
		"exit 0\n"
	if err := os.WriteFile(systemctl, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	runHook := func(extra map[string]string) ([]string, string, error) {
		_ = os.Remove(logPath)
		env := map[string]string{
			"HOME":          home,
			"PATH":          fakeBin + ":/usr/bin:/bin",
			"SYSTEMCTL_LOG": logPath,
		}
		maps.Copy(env, extra)
		var errBuf bytes.Buffer
		_, err := sync.SyncWorkstationHooks(t.Context(), sync.HooksOptions{
			Source: root,
			Home:   home,
			OSName: "linux",
			Write:  true,
			Env:    env,
			Stderr: &errBuf,
		})
		var calls []string
		if raw, rerr := os.ReadFile(logPath); rerr == nil && len(raw) > 0 {
			calls = strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
		}
		return calls, errBuf.String(), err
	}

	calls, notice, err := runHook(map[string]string{"NO_MANAGER": "1"})
	if err != nil || strings.Join(calls, "|") != "--user show-environment" || notice != "" {
		t.Fatalf("NO_MANAGER = (%v, %q, %v)", calls, notice, err)
	}

	wantReload := strings.Join([]string{
		"--user show-environment",
		"--user daemon-reload",
		"--user start antigravity-cli-daemon-update.timer",
		"--user is-active --quiet antigravity-cli-daemon.service",
	}, "|")
	calls, notice, err = runHook(nil)
	if err != nil || strings.Join(calls, "|") != wantReload || notice != "" {
		t.Fatalf("first run = (%v, %q, %v)", calls, notice, err)
	}

	calls, notice, err = runHook(nil)
	if err != nil || strings.Join(calls, "|") != "--user show-environment" || notice != "" {
		t.Fatalf("second run = (%v, %q, %v)", calls, notice, err)
	}

	timer := filepath.Join(units, "antigravity-cli-daemon-update.timer")
	if err := os.WriteFile(timer, []byte("[Unit]\nDescription=updated\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	calls, notice, err = runHook(map[string]string{"DAEMON_ACTIVE": "1"})
	if err != nil || strings.Join(calls, "|") != wantReload || !strings.Contains(notice, "systemctl --user restart antigravity-cli-daemon.service") {
		t.Fatalf("active daemon update = (%v, %q, %v)", calls, notice, err)
	}

	failReload := "#!/bin/sh\nif [ \"$2\" = \"daemon-reload\" ]; then echo \"bus error\" >&2; exit 1; fi\nexit 0\n"
	if err := os.WriteFile(systemctl, []byte(failReload), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(timer, []byte("[Unit]\nDescription=fail-reload\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runHook(map[string]string{"DAEMON_ACTIVE": "1"}); err == nil || !strings.Contains(err.Error(), "daemon-reload failed") {
		t.Fatalf("expected daemon-reload failure, got %v", err)
	}

	failStart := "#!/bin/sh\nif [ \"$2\" = \"start\" ]; then echo \"unit missing\" >&2; exit 1; fi\nif [ \"$2\" = \"is-active\" ]; then exit 0; fi\nexit 0\n"
	if err := os.WriteFile(systemctl, []byte(failStart), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, notice, err := runHook(nil); err == nil || !strings.Contains(err.Error(), "start antigravity-cli-daemon-update.timer failed") || notice != "" {
		t.Fatalf("expected start failure without notice, got (%q, %v)", notice, err)
	}
}

func TestStaleSupagentsRejectsSymlinkedDirectory(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(outside, "fmind-review-old.md")
	if err := os.WriteFile(victim, []byte("# victim\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(filepath.Join(home, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(home, ".agents", "supagents")); err != nil {
		t.Fatal(err)
	}
	if _, err := sync.StaleSupagents(home, nil); err == nil || !strings.Contains(strings.ToLower(err.Error()), "symlink") {
		t.Fatalf("expected symlink refusal, got %v", err)
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatalf("victim file missing: %v", err)
	}
}
