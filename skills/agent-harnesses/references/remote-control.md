---
name: remote-control
description: "Headless agy Remote Control: session tunnels, daemon, and project registry."
---

# Headless Remote Control

Run Remote Control from the CLI without the desktop app ([docs](https://antigravity.google/docs/remote-control/)). `agy remote-control status` is read-only, while `start` registers or restarts and `stop` unregisters. Restart only when idle and verify the browser project picker separately.

## Session Tunnels & Machine Daemon

- **Session tunnels**: `agy --remote-control` or `/remote-control` (`/remote-control off` closes) opens an ephemeral tunnel for one CLI process, keeping settings CLI-controlled (not toggleable from the browser). Requires subscription or org Remote Control access and is unsupported under `AGY_ADC_AUTH` or `GEMINI_API_KEY` (exits `2`).
- **Machine daemon**: Runs as user unit `antigravity-cli-daemon` on Linux (`journalctl --user -u antigravity-cli-daemon -n 50`, boot-scoped unless `start --session` makes it login-scoped) or a login-scoped LaunchAgent on macOS (`~/Library/Logs/antigravity-cli-daemon.log`), and also serves local `sharedServer: "auto-start"` CLI tabs (`agy server status`). `start --name <name>` sets `cliRemoteControlHostname` (`remoteControlHostname` is desktop-only), Browser Settings sync supported CLI keys back to `settings.json`, and "Always allow" approvals write to `config.json`.
- **Config reloads and updates**: The daemon reads `~/.gemini/config/config.json` only on start, launched on Linux via a fish drop-in through the [`agy` shell setup](agy-cli/GUIDE.md#settings-hooks--permissions) (`env.fish` included). Live WebRTC sessions hold a 2-minute lost-contact grace window (`1.5.32+`), and headless runs (`-p`, `stream-json`) stay excluded from Remote Control lists until resumed interactively (`1.6.0+`). Any `agy` launch can self-update `~/.local/bin/agy`, leaving a Linux daemon on a `(deleted)` `/proc/<MainPID>/exe`. Because restarts kill active remote tasks and `agy` exposes no daemon busy signal, Linux `antigravity-cli-daemon-update.timer` restarts stale binaries at 04:30 and `chezmoi apply` reloads units without restarting.

## Project Registry & Conversation Maintenance

- **Project registry**: The picker lists `~/.gemini/config/projects/<id>.json` (`^[a-z0-9][a-z0-9-.:]*[a-z0-9]$`) in `os.ReadDir` order. `dot trust` (run on apply) additively registers `trust.agy_projects` from `~/.config/dot.yaml` (default `local-fmind-dot.json` for `fmind/dot`, see [daily workflows](../../dot-cli/references/daily-workflows.md)), aborting on malformed JSON.
- **Managing project entries**: Prefer `/projects` (`1.5.0+`) to manage folder projects (note `default-cli-project.json` sorts before `local-<slug>.json`). To reorder or add folderless `--project ID` buckets (unknown IDs fall back to default CLI Project), write `0600` `<id>.json` (`{"id", "name", "projectResources": {"resources": [{"folderUri": "file:///..."}]}}`, or `{}` when folderless).
- **Conversation index, compaction, and pruning**: `agy` rebuilds project listings on start from conversation files and summary caches (`jetbox_summaries_proto.pb`, `agyhub_summaries_proto.pb`), and `1.5.15+` removed the 500-conversation auto-prune cap. Compact or prune via `agy` rather than unlinking files or editing the index (`F4` in `/resume`, the app menu, or the CLI below).

```bash
agy conversations list
agy conversations compact --dry-run
# bulk prune (1.5.19+):
agy conversations clean --dry-run --older-than <dur> --keep-recent <n> --min-size <bytes>
```
