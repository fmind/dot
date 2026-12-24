# Brain Framework Authoring Contracts

Contracts for [bf](../SKILL.md) (check `bf schema` for live `bf.yaml` keys).

## Notes, Frontmatter, and Links

- **Layout**: Notes live in `concepts/`, `projects/`, `actions/`, loops in `sensors/`, `routines/`, `agents/`, and conventions in `clients/`, `prompts/`.
- `0700`/`0600` JSONL lives in `memories/_notes.jsonl`, `memories/<source>.jsonl`, and `logs/<loop>.jsonl`, indexed in `.bf/cache/index.sqlite3`.
- **Frontmatter**: `type`, `status`, `created`, `updated`, `description`, plus optional `stale_after`, `superseded_by`, `resource`, `license`, `sources`, `generated`, `verified`, `url`, `links`, `review_aliases: true`.
- **Reserved keys**: Never set `id`, `ref`, `source`, `kind`, `text`, `headings`, `tasks`, `sha256`, or `ingested_at`.
- **Actions**: `actions/<slug>.md` or `actions/<slug>/index.md` (`status: open` then `done`), dates in `created:`, private `actions/*/**/{inputs,outputs}` (`0700`, gitignored).
- **Anchors and sections**: Space-separate `#id` attributes (never `?`). Split sections over `~100 lines` or `~8 KiB` with `###` `{#id}`.
- **Links and lineage**: Use pure relative CommonMark (`[Note](../concepts/x.md#sec)`, `[Record](source:id)`), never `bf://`, `{rel=...}`, or `?rel=...`.
- Cross-brain links hit sibling notes only.
- Use `{to, rel}` in `links:` (`owner`/`part-of`/`depends-on` skip `newer_evidence`) and keep origin URLs, paths, or `<source>:<id>`.

## Loops, Sources, and Views (`bf.yaml`)

- **Commands and ingest**: `run:` takes literal `argv` (`shell=False`), omitted only for zero-arg `<dir>/<name>{,.sh,.py}`.
- `ingest:` takes `upsert`, `snapshot`, `{mode, schema, search: exclude}`, or `false`, never with `emit:` or `mode: daemon`.
- **Daemons**: `mode: daemon` runs under `bf watch` only (`bf run` exits `2`) and forbids `when:`, `window:`, `ingest:`, `timeout:`, `pool:`, `gate:`, `gate_timeout:`, and `network:`.
- **Pools and groups**: `concurrency:` maps pool names to integer limits (e.g. `{default: 4, agents: 2}`).
- `groups.<name>:` shares `pool`, `timeout`, `active_hours`, `ingest`, `window`, `view`, `env`, `env_from`, `gate`, `gate_timeout`, `network`, and `home`.
- Daemons inherit `view`, `env`, `env_from`, and `home` only.
- **Gates and isolation**: `gate:` exits `10` (skip), `75` (defer), or `0` (pipe stdout to stdin). `home: isolated` confines `HOME`/`XDG_*` to `0700` `.bf/state/<loop>/home/`, and `network: true` pauses offline.
- **Sources, views, triggers**: Declare `bf ingest`-only `sources:` and `views:` (`exclude_attrs` needs `bf view export`, `allow_intents` gates `bf intent propose`).
- `group:` filters status/run, schedules use `name:` (`BF_SCHEDULE`), `cron:` uses `max_delay:`, events use `cooldown:`, and both take `active_hours: "HH:MM-HH:MM"`.
- **Exits**: `10` skips and advances cursor. `75` defers, holds watermark, and backs off silently.
- **Secrets, I/O, tokens**: Allowlist secrets via `env_from:` (loader, proxy, git, `TMPDIR`, `VIRTUAL_ENV`, `UV_*`, `PIP_*`, `PATH`, `HOME`, `BF_*` blocked).
- `stdin` gets events JSONL, `stdout` emits records (`{"incomplete": ...}` optional) or events, and `stderr` redacts into `logs/<loop>.jsonl` (`last_run <= 4 KiB`).
- Tokens: `{{brain}}`, `{{loop}}`, `{{state}}`, `{{start}}`, `{{end}}`.
- Env: `BF_TRIGGER`, `BF_RUN`, `BF_SCHEDULE`, `BF_CHANGED_REFS`.

## Safe Recovery

- Send `SIGUSR1` to wake backoffs. Never hand-edit `memories/*.jsonl` or delete `.bf/state/`.
- Use `bf state kv` (`0600`), keep `timers.json`/`intents.json` on prune, and soft-delete via `memories/<source>.forgotten`.

```bash
bf status --watch 2                      # live-refresh read-only status (default 2s)
bf state reset <loop> --errors --dry-run # clear errors/backoff/dead-letters, keep cursors
bf state prune --dry-run                 # preview orphan state/log cleanup
rm -rf .bf/cache && bf build             # rebuild corrupt cache (stop bf watch first)
```
