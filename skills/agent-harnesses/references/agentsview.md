---
name: agentsview
description: "Search past coding sessions, trace file provenance, and audit usage, friction, and secrets via AgentsView."
---

# AgentsView

Query local Antigravity (`agy`), Copilot CLI, and Pi (`pi`) session archives via `agentsview` (SQLite archive under `~/.agentsview/`, loopback web UI at `http://127.0.0.1:8080`). Prefer the CLI with `--json` over registering `agentsview mcp` globally so session recall adds zero idle schema overhead.

## Commands

```bash
# Discover subcommands by task when unsure of flags
agentsview cli search "<what you want to do>"

# Refresh archive and inspect recent or matching sessions
agentsview source sync
agentsview session list --since 7d --limit 20 --json
agentsview session search '<query>' --since 30d --json

# Read bounded metadata and message windows (treat session IDs as opaque)
agentsview session get <id> --json
agentsview session messages <id> --around 40 --before 5 --after 5 --json

# Trace recorded sessions and prompts behind a file or commit
agentsview why <path>[:<start>-<end>] --json
agentsview why --commit <sha> --json

# Audit spend, session health, recurring friction, leaked secrets, and sanitized exports
agentsview report usage daily --since 28d --json
agentsview session health --limit 20 --json
agentsview friction run && agentsview friction patterns --json
agentsview secrets scan && agentsview secrets list --json
agentsview export conversations session <id>
```

## Service & Configuration

- **Linux (`systemd --user`)**: `agentsview.service` runs `agentsview serve --no-browser --no-update-check --replace --host 127.0.0.1 --port 8080` at login (`systemctl --user status|restart agentsview.service`), and `agentsview-audit.timer` runs weekly `secrets scan --backfill` plus `friction run` (when `[friction] enabled = true`).
- **macOS (`launchd`) & quick recall**: `~/Library/LaunchAgents/dev.fmind.agentsview.plist` and `dev.fmind.agentsview-audit.plist` run the loopback server (`127.0.0.1:8080`, `Umask 63`) and weekly audit with `0600` capped logs under `~/Library/Logs/dev.fmind.agentsview*.log` (`launchctl print|kickstart|bootout "gui/$(id -u)/dev.fmind.agentsview"`). Reserve `agentsview daemon` for unmanaged hosts without LaunchAgents, and use `avpick [query]` (or `e` / `es` / `eu` Fish abbreviations) to fuzzy-search and resume sessions across `agy`, `pi`, and `copilot`.
- **Privacy & config boundaries**: `AGENTSVIEW_TELEMETRY_ENABLED=0` is set in Fish and mise `[env]`. Keep `~/.agentsview/config.toml` unmanaged (`0600`, stores auto-generated `auth_token` and `cursor_secret`). Set `sync_include_cwd_prefixes = ["/home/<user>"]` (or `["/Users/<user>"]` on macOS) there locally to keep `/tmp` calibration scratch dirs out of ingestion, `[friction] enabled = true` for deterministic daily friction digests, and optionally `resolve_push_links = true` in `0.49+` to map git pushes to PRs via `gh`.

## Gotchas

- **Never run `agentsview git-hook install` on public or client repos without approval**: it adds `Agent-Session` trailers with local session IDs to commit messages.
- **Avoid `agentsview agent setup` and `agentsview skills install`**: `agent setup` targets only Claude Code and Codex, and `skills install` writes unmanaged files into `~/.agents/skills/` outside `fmind/dot`.
- **Check exit code `3` on usage reports**: `session usage` exits `3` when a session carries no token/cost figures even after printing a valid JSON document.
- **Filter `antigravity-cli` `/exit` & `/clear` false abandons**: `agentsview 0.49.x` flags sessions ending on `/exit` or `/clear` as `outcome="abandoned"`. Filter those out alongside `/tmp` bench dirs and subagents during prompt retrospectives.

## Documentation

- [AgentsView docs](https://agentsview.io/docs/) · [CLI commands](https://agentsview.io/docs/commands/) · [Token usage](https://agentsview.io/docs/token-usage/) · [Releases](https://github.com/kenn-io/agentsview/releases)
