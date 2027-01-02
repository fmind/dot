---
name: loops
description: "Author, run, debug, and recover Brain Framework loops, daemons, groups, and views."
---

# Loops, Daemons, and Recovery

Author, run, debug, and recover Brain Framework loops (`bf.yaml`).

Run `bf schema` and `bf --help` for exhaustive YAML keys and flags.

## `bf.yaml` loop rules

- **Explicit executables (`shell=False`)**: Use literal `run:` argv plus optional `args:` because `bf` never scans folders or shebangs.
- **Binary verification**: Run `bf check --only loops` to verify owner-exec POSIX bins.
- **Ingest vs emit vs daemon**: `ingest:` conflicts with `emit:` and `mode: daemon`, and manual `bf ingest` streams belong under `sources:`.
- **Isolation**: `home: isolated` confines `HOME` to `0700` `.bf/state/<loop>/home/` and `require_network: true` gates offline loops.
- **Views**: `view:` binds `BF_VIEW` fail-closed.
- **Secret allowlists**: Allowlist host vars via `env_from:` (no `.env` loading), noting linker, proxy, git, `UV_*`, `PIP_*`, `PATH`, `HOME`, and `BF_*` keys are blocked.

## Streams & exit codes

| Surface                   | Contract                                                                                                             |
| ------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| `stdin` / `stdout`        | Matched events as JSONL on `stdin`, records (`ingest:`) or events (`emit:`) as JSON/JSONL on `stdout`                |
| `stderr`                  | Redacted structured logs appended to `logs/<loop>.jsonl`                                                             |
| Exit `10` (`skipped`)     | Marks cycle skipped and advances cursors without `last_change`                                                       |
| Exit `75` (`EX_TEMPFAIL`) | Defers cycle or daemon, holds watermarks, backs off exponentially without `failed`, excluded from `bf logs --errors` |

## Operate & recover

- **Observe `bf watch`**: Check `bf status --every 2s` and never launch two supervisors.
- **Wake immediately**: Send `SIGUSR1` to wake daemon backoffs and retry backed-off scheduled or event loops.
- **Clear errors vs cursors**: `bf state reset <loop> --errors` clears failure/backoff/dead-letter state keeping cursors (omit `--errors` to reset cursors).
- **Rebuild cache**: Stop `bf watch`, delete only `.bf/cache/` (never `.bf/state/`), then run `bf build`.
- **Soft-deletes**: List deleted record IDs in `memories/<source>.forgotten`.

```bash
bf status --loops && bf logs <loop> --errors
bf run <loop> --dry-run
bf state reset <loop> --errors && bf state prune
```
