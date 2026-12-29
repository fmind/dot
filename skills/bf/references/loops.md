---
name: loops
description: "Author, run, debug, and recover Brain Framework loops, daemons, groups, and views."
---

# Loops, Daemons, and Recovery

Author, run, debug, and recover Brain Framework loops (`bf.yaml`, `version: 26`). Run `bf schema` for exhaustive YAML keys.

## `bf.yaml` Loop Rules

- **Explicit executables (`shell=False`)**: Use literal `run:` argv plus optional `args:` because `bf` never scans folders or shebangs.
- `bf check --only loops` verifies owner-exec POSIX bins (not group or world writable).
- **Ingest vs emit vs sources**: `ingest:` conflicts with `emit:` and `mode: daemon`.
- Manual `bf ingest` streams belong under `sources:` and cannot duplicate `loops.<name>.ingest:`.
- **Pools and groups**: `workers` takes `1..32` or `{pool: workers}`, and `groups.<name>:` shares defaults (opt out of group `ingest:` via `false`).
- **Daemons (`mode: daemon`)**: Run under `bf watch` and inherit only `run`, `view`, `env`, `env_from`, and `home`.
- Daemons forbid `when:`, `window:`, `timeout:`, `pool:`, `ingest:`, and `network:`.
- **Schedule triggers**: `cron:` and `every:` take optional `name:` (`BF_SCHEDULE`), and `cron:` takes `max_delay:` (`1s..7d`).
- **Event triggers and quiet hours**: `event:` takes `debounce:` (`1s..1h`) and `cooldown:` (`1s..7d`), and triggers accept `active_hours: "HH:MM-HH:MM"`.
- **Home isolation**: `home: isolated` confines `HOME` to `0700` `.bf/state/<loop>/home/`.
- **Views**: `view:` binds `BF_VIEW` fail-closed (`exclude_attrs` and `source_filters` require `bf view export`).
- **Network gating**: `network: true` holds offline loops using `watch: {wake_settle}` and a TCP dial probe.
- **Secret allowlists**: Allowlist host vars via `env_from:` (no `.env` loading). Linker, proxy, git, `UV_*`, `PIP_*`, `PATH`, `HOME`, and `BF_*` keys are blocked.

## Streams, Environment, and Exit Codes

| Surface                   | Values / contract                                                                                                    |
| ------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| `stdin`                   | Matched events as JSONL                                                                                              |
| `stdout`                  | Records (`ingest:`) or events (`emit:`) as JSON or JSONL                                                             |
| `stderr`                  | Redacted structured logs appended to `logs/<loop>.jsonl`                                                             |
| Env (core)                | `BF_BRAIN`, `BF_LOOP`, `BF_STATE`, `BF_RUN`, `BF_TRIGGER`, `BF_VIEW`                                                 |
| Env (window)              | `BF_START`, `BF_END`, `BF_SCHEDULE`, `BF_EVENTS_MISSED`                                                              |
| `BF_CHANGED_REFS`         | JSON array (<=64 KiB) of changed refs                                                                                |
| Exit `10` (`skipped`)     | Marks cycle skipped and advances cursors without `last_change`                                                       |
| Exit `75` (`EX_TEMPFAIL`) | Defers cycle or daemon, holds watermarks, backs off exponentially without `failed`, excluded from `bf logs --errors` |

## Operate

```bash
bf status --loops                                # Per-loop health, failures, lag (--group <G>)
bf state show <loop>                             # Resolved config + checkpoint (.bf/state/loops/<loop>.json)
bf logs <loop> --errors                          # Redacted stderr/run logs (excludes exit 10/75)
bf run <loop> --dry-run                          # Preview without executing (--group <G>, globs, --all)
bf run --due                                     # Dispatch due event-driven and scheduled loops
bf run --failed --dry-run                        # Preview/rerun failed scheduled or manual loops
bf pause <loop> --for 2h && bf resume <loop>     # Mute without editing bf.yaml (globs or --all)
bf emit loop.wake --dedupe --data '{"id":"w1"}'  # Append deduplicated event
bf watch                                         # TUI cockpit (TTY), --no-tui (plain), --jsonl (stream)
```

## Recover

- **Observe `bf watch`**: Check `bf status --watch 2` and never launch two supervisors.
- **Immediate sweep**: Send `SIGUSR1` to wake daemon backoffs and retry backed-off scheduled or event loops immediately.
- **Clear errors vs cursors**: `bf state reset <loop> --errors` clears failure, backoff, and dead-letter state keeping cursors (omit `--errors` to reset cursors).
- **Prune orphans**: `bf state prune` drops orphan state, logs, and unlocked lock files.
- **State helpers**: Use `bf state seen|decide|cooldown <loop>` for confined dedupe, suppressions, and cooldowns.
- **Rebuild cache**: Stop `bf watch`, delete only `.bf/cache/` (never `.bf/state/`), then run `bf build`.
- **Soft-deletes**: List deleted record IDs in `memories/<source>.forgotten`.
