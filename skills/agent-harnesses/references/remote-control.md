---
name: remote-control
description: "Headless agy Remote Control: session tunnels, daemon, and project registry."
---

# Headless Remote Control

Run Remote Control from the CLI without the desktop app ([docs](https://antigravity.google/docs/remote-control/)).

Restart only when idle and verify the browser project picker separately.

```bash
agy remote-control status
agy remote-control start
agy remote-control stop
```

## Session Tunnels & Machine Daemon

### Tunnels and daemon

- **Session tunnels**: Start an ephemeral tunnel for one CLI process with `/remote-control` (or `/remote-control off` to close) while keeping settings CLI-controlled.
- **Tunnel access limits**: Remote Control requires subscription or org access and exits `2` under `AGY_ADC_AUTH` or `GEMINI_API_KEY`.
- **Machine daemon**: Runs as `antigravity-cli-daemon` on Linux (boot-scoped unless `start --session` makes it login-scoped).
- On macOS it runs as a login-scoped LaunchAgent logging to `~/Library/Logs/antigravity-cli-daemon.log`.
- **Shared server and hostnames**: Also serves `sharedServer: "auto-start"` CLI tabs, and `start --name <name>` sets `cliRemoteControlHostname`.
- Browser Settings sync supported CLI keys to `settings.json`, and "Always allow" approvals write to `config.json`.

```bash
agy --remote-control
journalctl --user -u antigravity-cli-daemon -n 50
agy server status
```

### Reloads and updates

- **Config reload timing**: Reads `~/.gemini/config/config.json` only on start.
- On Linux it launches via a systemd drop-in (`path.conf`) running `%h/.local/bin/dot-harness agy remote-control serve` with inline `Environment=` vars per [agy-cli](agy-cli/GUIDE.md#settings-hooks--permissions).
- **Grace window**: Live WebRTC sessions hold a 2-minute lost-contact grace window.
- **Headless runs**: `-p` and `stream-json` runs stay excluded from Remote Control lists until resumed interactively.
- **Self-update stale binaries**: Any `agy` launch can self-update `~/.local/bin/agy`, leaving a Linux daemon on a deleted `/proc/<MainPID>/exe`.
- **Scheduled restarts**: Linux `antigravity-cli-daemon-update.timer` checks `agy server status` at `04:30`.
- Defers restarting stale binaries when active turns are non-zero or status is unrecognized, while `chezmoi apply` reloads units without restarting.

## Project Registry & Conversation Maintenance

- **Project registry**: Picker lists `~/.gemini/config/projects/<id>.json` (`^[a-z0-9][a-z0-9-.:]*[a-z0-9]$`) in `os.ReadDir` order.
- **Additive registration**: `dot trust` runs on apply to register `trust.agy_projects` (default `local-fmind-dot.json`) per [daily workflows](../../dot-cli/references/daily-workflows.md).
- Registration aborts on malformed JSON in `~/.config/dot.yaml`.
- **Managing entries**: Prefer `/projects` for folder projects (`default-cli-project.json` sorts before `local-<slug>.json`).
- Write `0600` `<id>.json` files manually for folderless `--project ID` buckets.
- **Conversation maintenance**: `agy` rebuilds project listings from conversation files and summary caches without a 500-conversation cap.
- Sole CLI reference for compacting or pruning threads (`F4` in `/resume` also deletes):

```bash
agy conversations list
agy conversations compact --dry-run
agy conversations clean --dry-run --older-than <dur> --keep-recent <n> --min-size <bytes>
```
