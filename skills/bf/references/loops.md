---
name: loops
description: "Author, run, debug, and recover Brain Framework loops, daemons, groups, and views."
---

# Loops, Daemons, and Recovery

Reference for authoring, running, debugging, and recovering Brain Framework loops (`bf.yaml`, `version: 25`).

## `bf.yaml` Loop Rules

### Commands and outputs

- **Commands**: Use literal `run:` argv on the loop or its group (`shell=False`), plus optional `args:` appended to the resolved command.
- **Explicit executables only**: `bf` never scans folders, checks extensions, or inspects shebangs. `bf check --only loops` verifies POSIX executable readiness.
- **Ingest vs emit**: Explicit `ingest:` (`upsert`, `snapshot`, `{mode, schema, search}` targeting `memories/<loop>.jsonl`, or `false` to opt out of a group default) is mutually exclusive with `emit:` and `mode: daemon`.
- **Manual sources**: Declare `bf ingest`-only memory streams under top-level `sources:` (`{description?, schema?, search?: exclude}`). A name cannot appear in both `sources:` and `loops.<name>.ingest:`.

### Pools, groups, and daemons

- **Concurrency**: Accept integer `workers` (`1..32`) or `{pool: workers}` maps.
- **Groups**: Declare reusable `pool`, `timeout`, `active_hours`, `debounce`, `run`, `ingest`, `window`, `view`, `env`, `env_from`, `network`, and `home` defaults under top-level `groups.<name>:`.
- **Inheritance**: Loops inherit group defaults via `group: <name>` and opt out of group `ingest:` with `false`.
- **Daemon inheritance**: Daemons inherit only `run`, `view`, `env`, `env_from`, and `home`.
- **Daemon limits**: `mode: daemon` runs under `bf watch` and forbids `when:`, `window:`, `timeout:`, `pool:`, `ingest:`, and `network:`.

### Views, isolation, and exit codes

- **Group and glob filters**: Use `group:` labels with `bf status --loops --group <G>` and `bf run --group <G> [--due|--failed]`, or globs and `--all` on `run`, `pause`, `resume`, and `state reset`.
- **Views**: Optional `view:` binds `BF_VIEW` fail-closed (`exclude_attrs` is export-only via `bf view export <VIEW> <DEST>`, which scrubs out-of-view links).
- **Home isolation**: `home: isolated` confines `HOME` to `0700` `.bf/state/<loop>/home/`.
- **Network gating**: `network: true` holds loops while offline using `watch: {wake_settle}` and a built-in TCP dial probe.
- **Exit `10` (`skipped`)**: Marks a cycle skipped and advances cursors without `last_change`.
- **Exit `75` (`EX_TEMPFAIL`)**: Marks a cycle or daemon deferred, holds watermarks, backs off exponentially without setting `failed`, and stays excluded from `bf logs --errors`.

### Triggers and secrets

- **Schedule triggers**: `cron:` and `every:` accept optional `name:` (exposed via `BF_SCHEDULE`), and `cron:` accepts optional `max_delay:` (`1s..7d`).
- **Event triggers**: `event:` accepts `debounce:` (`1s..1h`) and `cooldown:` (`1s..7d`).
- **Quiet hours**: Schedule and event triggers accept `active_hours: "HH:MM-HH:MM"` in brain `timezone:`.
- **Secret allowlists**: Allowlist host environment variables in per-loop `env_from:` or `groups.<name>.env_from:` (no `.env` file loading).
- **Blocked env keys**: Linker, proxy, git, `UV_*`, `PIP_*`, `PATH`, `HOME`, and `BF_*` keys are blocked.

## Streams and Environment

- **`stdin`**: Matched events as JSONL.
- **`stdout`**: Records (`ingest:`) or events (`emit:`) as JSON/JSONL.
- **`stderr`**: Redacted structured logs appended to `logs/<loop>.jsonl`.
- **Environment (core)**: `BF_BRAIN`, `BF_LOOP`, `BF_STATE` (`.bf/state/<loop>/`), `BF_RUN`, `BF_TRIGGER`, `BF_START`, `BF_END`, and `BF_VIEW`.
- **Environment (events)**: `BF_SCHEDULE`, `BF_EVENTS_MISSED`, and JSON-array `BF_CHANGED_REFS` (bounded to 64 KiB).

## Operate

```bash
bf status --loops                                # Per-loop health, failures, lag
bf state show <loop>                             # Resolved loop config + checkpoint (.bf/state/loops/<loop>.json)
bf logs <loop> --errors                          # Inspect redacted stderr/run logs (excludes exit 10/75)
bf run <loop> --dry-run                          # Preview selected loop without executing
bf run --due                                     # Dispatch due event-driven and scheduled loops
bf run --failed --dry-run                        # Preview/rerun failed scheduled/manual loops
bf pause <loop> --for 2h && bf resume <loop>     # Mute without editing bf.yaml (accepts globs or --all)
bf emit loop.wake --data '{"id":"w1"}'           # Append deduplicated event
bf watch                                         # Read-only Bubble Tea v2 cockpit (TTY default)
bf watch --no-tui                                # Headless plain text snapshot stream (also default when piped)
bf watch --jsonl                                 # Headless streaming JSONL telemetry
```

## Recover

- **Observe `bf watch`**: Inspect with `bf status --watch 2` and never launch two supervisors.
- **Immediate sweep**: Send `SIGUSR1` to wake daemon backoffs and retry backed-off scheduled/event loops immediately.
- **Clear errors only**: Run `bf state reset <loop> --errors` to clear failure, backoff, deferred, and dead-letter state without wiping cursors.
- **Reset cursors**: Run `bf state reset <loop>` to reset cursors completely.
- **Prune orphans**: Run `bf state prune` to clean orphaned state files, dirs, logs, and unlocked lock files.
- **Rebuild cache**: Stop `bf watch`, delete only `.bf/cache/` (never `.bf/state/`), then run `bf build`.
- **Soft-delete records**: List IDs in `memories/<source>.forgotten`.
