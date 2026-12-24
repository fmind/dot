---
name: remote-control
description: "Headless agy Remote Control: session tunnels, daemon, and project registry."
---

# Headless Remote Control

Run Remote Control from the CLI without the desktop app.

Restart only when idle and verify the browser project picker separately.

```bash
agy remote-control status
# Register/restart or unregister:
agy remote-control start
agy remote-control stop
```

## Session Tunnels & Machine Daemon

### Tunnels and daemon

- **Session tunnels**: Start an ephemeral tunnel for one CLI process with `/remote-control` (or `/remote-control off` to close) while keeping settings CLI-controlled.
- **Tunnel access limits**: Remote Control requires subscription or org access and exits `2` under `AGY_ADC_AUTH` or `GEMINI_API_KEY`.
- **Machine daemon**: Runs as user unit `antigravity-cli-daemon` on Linux (boot-scoped unless `start --session` makes it login-scoped) or a login-scoped LaunchAgent on macOS (`~/Library/Logs/antigravity-cli-daemon.log`).
- **Shared server and hostnames**: The daemon also serves `sharedServer: "auto-start"` CLI tabs, and `start --name <name>` sets `cliRemoteControlHostname`.
- Browser Settings sync supported CLI keys to `settings.json`, and "Always allow" approvals write to `config.json`.

```bash
# Ephemeral tunnel for one session:
agy --remote-control
# Check Linux daemon logs and shared server status:
journalctl --user -u antigravity-cli-daemon -n 50
agy server status
```

### Reloads and updates

- **Config reload timing**: The daemon reads `~/.gemini/config/config.json` only on start.
- On Linux it launches via a systemd drop-in (`path.conf`) running `%h/.local/bin/dot-harness agy remote-control serve` with inline `Environment=` vars per the [`agy` shell setup](agy-cli/GUIDE.md#settings-hooks--permissions).
- **Grace window and headless runs**: Live WebRTC sessions hold a 2-minute lost-contact grace window, and headless `-p` or `stream-json` runs stay excluded from Remote Control lists until resumed interactively.
- **Self-update stale binaries**: Any `agy` launch can self-update `~/.local/bin/agy`, leaving a Linux daemon on a deleted `/proc/<MainPID>/exe`.
- **Scheduled restarts**: Linux `antigravity-cli-daemon-update.timer` checks `agy server status` at `04:30`.
- It defers restarting stale binaries when active turns are non-zero or status is unrecognized, while `chezmoi apply` reloads units without restarting.

## Project Registry & Conversation Maintenance

- **Project registry**: The picker lists `~/.gemini/config/projects/<id>.json` (`^[a-z0-9][a-z0-9-.:]*[a-z0-9]$`) in `os.ReadDir` order.
- **Additive registration**: `dot trust` runs on apply to register `trust.agy_projects` from `~/.config/dot.yaml` (default `local-fmind-dot.json`) per [daily workflows](../../dot-cli/references/daily-workflows.md), aborting on malformed JSON.
- **Managing entries**: Prefer `/projects` for folder projects, noting `default-cli-project.json` sorts before `local-<slug>.json`, or write `0600` `<id>.json` for folderless `--project ID` buckets.
- **Conversation maintenance**: `agy` rebuilds project listings from conversation files and summary caches without a 500-conversation cap.
- Compact or prune via `F4` in `/resume` or the CLI below rather than unlinking files.

```bash
agy conversations list
agy conversations compact --dry-run
# Bulk prune:
agy conversations clean --dry-run --older-than <dur> --keep-recent <n> --min-size <bytes>
```

## Documentation

- [Remote Control docs](https://antigravity.google/docs/remote-control/)
- [agy-cli](agy-cli/GUIDE.md)
- [daily workflows](../../dot-cli/references/daily-workflows.md)
