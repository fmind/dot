---
name: scheduled-jobs
description: "Schedule/debug local jobs via systemd timers, launchd."
---

# Scheduled Jobs

Schedule bounded commands via native user schedulers and verify triggered runs.

[python/script](../../python/references/script.md) owns scripts, and [mise](../../mise/SKILL.md) owns tasks.

## Workflow

1. **Preserve existing schedulers**: Keep existing project schedulers unless migrating, and leave harness-native schedules to host skills.
1. **Stay in user space**: Never use `sudo`, system units, or `loginctl enable-linger` unasked, and note if availability exceeds logged-in sessions.
1. **Lock and gate execution**: Invoke an absolute executable path with locked dependencies and a single-writer lock, enabling only after user approval.
1. **Choose miss behavior**: Pick skip vs coalesce deliberately for missed or timed-out runs, and reconcile state before re-running mutations.
1. **Verify real triggers**: Prove an actual scheduled firing and its application outcome (manual runs, `plutil`, or `kickstart` are partial proof).

## Linux user timers (`systemd --user`)

Keep paired `<name>.service` and `<name>.timer` in the owning repo (installed under `~/.config/systemd/user/`).

- **Oneshot timeout**: Bound `Type=oneshot` with `TimeoutStartSec`, since `RuntimeMaxSec` ignores oneshot activation.
- **OOM and catch-up**: Keep default `OOMPolicy=stop` (`continue` is for daemons), and omit `Persistent=true` when catch-up coalescing is unwanted.
- **Drop-ins**: Put overrides under `~/.config/systemd/user/<unit>.d/<name>.conf`, clearing `ExecStart=` or `OnCalendar=` with an empty line before reassigning.
- **Stopping and contention**: Timers skip active services while manual runs still need a lock, and `disable --now` stops future triggers without killing an active run.

```bash
systemd-run --user --wait --pipe --collect -p WorkingDirectory="$HOME/projects/example" -- "$HOME/.local/bin/mise" run report
systemd-analyze --user verify report.service report.timer
systemd-analyze calendar '*-*-* 09:00:00 Europe/Paris'
# after approval and install:
systemctl --user daemon-reload && systemctl --user enable --now report.timer
systemctl --user show report.service -p DropInPaths -p Result -p ExecMainStatus
journalctl --user -u report.service -n 50 --no-pager
```

## macOS LaunchAgents (`launchd`)

Version plists in the owning repo, generate via Python `plistlib`, and deploy to `~/Library/LaunchAgents/`.

- **`ProgramArguments`**: Literal arg array starting with an absolute executable (`~`, `$HOME`, and globs never expand).
- **`EnvironmentVariables`**: Explicit non-secret env vars only (login shell is not inherited).
- **Lifecycle**: Omit `KeepAlive` and `RunAtLoad` unless requested, and enforce timeouts in-app (`ExitTimeOut` is shutdown grace only).
- **Sleep behavior**: `StartCalendarInterval` coalesces wake-from-sleep misses only.
- **Existing labels**: Check Login Items & Extensions (or `sfltool dumpbtm`) if BTM blocks `bootstrap`.
- **Kickstart and unload**: Omit `-k` on `kickstart` unless killing active runs, and unload with `launchctl bootout`.

```bash
plutil -lint "$HOME/Library/LaunchAgents/dev.example.report.plist"
# after approval and install:
launchctl bootstrap "gui/$(id -u)" "$HOME/Library/LaunchAgents/dev.example.report.plist"
launchctl print "gui/$(id -u)/dev.example.report"
launchctl kickstart "gui/$(id -u)/dev.example.report"
```
