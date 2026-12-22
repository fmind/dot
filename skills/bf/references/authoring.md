# Brain Framework Authoring Contracts

Supporting contracts for [Use Brain Framework](../SKILL.md) (check `bf schema` for live `bf.yaml` keys).

## Notes, Frontmatter, and Links

### Brain layout

- **Directories**: Notes live in `concepts/`, `projects/`, and `actions/`, loops in `sensors/`, `routines/`, and `agents/`, and convention folders in `clients/` and `prompts/`.
- **Records and cache**: `0700`/`0600` JSONL lives in `memories/_notes.jsonl`, `memories/<source>.jsonl`, and `logs/<loop>.jsonl`, indexed in `.bf/cache/index.sqlite3`.

### Frontmatter and actions

- **OKF v0.3**: Use `type`, `status`, `created`, `updated`, and `description`, plus optional `stale_after`, `superseded_by`, `resource`, `license`, `sources`, `generated`, `verified`, `url`, `links`, and `review_aliases: true`.
- **Alias reviews**: Set `review_aliases: true` only when incoming `entity:`/`aliases:` links should trigger `bf review` `newer_evidence`.
- **Reserved keys**: Never set `id`, `ref`, `source`, `kind`, `text`, `headings`, `tasks`, `sha256`, or `ingested_at`.
- **Actions**: Use `actions/<slug>.md` or `actions/<slug>/index.md` (`status: open`, then `done`), keeping dates in `created:` and private `actions/*/**/{inputs,outputs}` at mode `0700`, gitignored.

### Links and lineage

- **Anchors**: Separate `#id` attributes with spaces (never `?`), and split sections over `~100 lines` or `~8 KiB` with `###` `{#id}` (`bf check` flags `max_section_lines`, `max_section_bytes`, `citations`).
- **Inline links**: Use pure relative CommonMark (`[Note](../concepts/x.md#sec)`, `[Record](source:id)`, confined cross-brain paths), never `bf://`, `{rel=...}`, or `?rel=...`.
- **Cross-brain scope**: Cross-brain links and `bf read` target sibling notes only, never sibling `memories/*.jsonl` or action I/O.
- **Frontmatter links**: Use `{to, rel}` in `links:`, since inline links default to `rel=related-to` and incoming `owner`/`part-of`/`depends-on` edges skip `bf review` `newer_evidence`.
- **Lineage**: Preserve origin URLs (`url:` or `links:`), paths, or `<source>:<id>` refs when synthesizing notes from external pages, files, or memories.

### Query and read

- **Search**: `bf query` skips closed `actions/` unless `--all-statuses` (repeatable `-s/--scope`).
- **Read**: `bf read` supports `--meta`, `--outline`, `--shallow`, `--link-ids`, `--links`, `--no-urls`, `--match`, `--budget N`, `--max-bytes`, and `--full`.

## Loops, Sources, and Views (`bf.yaml`)

### Commands and modes

- **Commands**: `run:` takes literal `argv` (`shell=False`), omitted only for zero-arg `<dir>/<name>{,.sh,.py}` scripts.
- **Cycle `ingest:`**: Accepts `upsert`, `snapshot`, `{mode, schema, search: exclude}` (`memories/<loop>.jsonl`), or `false` (group opt-out), never with `emit:` or `mode: daemon`.
- **Daemons**: `mode: daemon` runs under `bf watch` only (`bf run` exits `2`) and forbids `when:`, `window:`, `ingest:`, `timeout:`, `pool:`, `gate:`, `gate_timeout:`, and `network:`.

### Pools, groups, and isolation

- **Pools and groups**: `concurrency:` takes `1..32` or `{pool: workers}`, and `groups.<name>:` shares `pool`, `timeout`, `active_hours`, `ingest`, `window`, `view`, `env`, `env_from`, `gate`, `gate_timeout`, `network`, and `home` (daemons inherit `view`, `env`, `env_from`, `home` only).
- **Pre-run gates**: `gate:` runs before `run:` (`10` skips, `75` defers, `0` pipes stdout to stdin).
- **Isolation**: `home: isolated` confines `HOME`/`XDG_*` to `0700` `.bf/state/<loop>/home/`, and `network: true` pauses while offline.

### Triggers, exits, and sources

- **Sources and views**: Declare `bf ingest`-only streams under `sources:` and allowlists under `views:` (`exclude_attrs` needs `bf view export`, `allow_intents` gates `bf intent propose`).
- **Triggers**: `group:` filters status/run, schedules take `name:` (`BF_SCHEDULE`), `cron:` takes `max_delay:`, events take `cooldown:`, and both take `active_hours: "HH:MM-HH:MM"`.
- **Exits**: Exit `10` skips and advances the cursor, while `75` defers, holds the watermark, and backs off silently.

### Secrets, I/O, and tokens

- **Secrets**: Allowlist via `env_from:` (loader, proxy, git, `TMPDIR`, `VIRTUAL_ENV`, `UV_*`, `PIP_*`, `PATH`, `HOME`, and `BF_*` are blocked).
- **Two-stream I/O**: `stdin` gets events JSONL, `stdout` emits records (optional `{"incomplete": ...}`) or events, and `stderr` redacts into `logs/<loop>.jsonl` (`last_run` caps at `4 KiB`).
- **Tokens**: `run:` expands `{{brain}}`, `{{loop}}`, `{{state}}`, `{{start}}`, `{{end}}`, while `BF_TRIGGER`, `BF_RUN`, `BF_SCHEDULE`, and `BF_CHANGED_REFS` arrive via env.

## Safe Recovery

- **Live status**: `bf status` reports health, and `bf status --watch [SECONDS]` live-refreshes the read-only status table (default `2`s).
- **State safety**: Send `SIGUSR1` to wake backoffs, and never hand-edit `memories/*.jsonl` or delete `.bf/state/`.
- **Clear errors**: `bf state reset <loop> --errors` clears failure, backoff, lag, and dead-letter state without wiping cursors, watermarks, or history.
- **KV, prune, deletes**: Use `bf state kv` (`0600`), dry-run `reset`/`prune` (keeps `timers.json`/`intents.json`), and soft-delete via `memories/<source>.forgotten`.

```bash
bf status --watch 2                      # live-refresh read-only status table
bf state reset <loop> --errors --dry-run # preview clearing errors/dead-letters
bf state prune --dry-run                 # preview orphan state/log cleanup
rm -rf .bf/cache && bf build             # rebuild corrupt cache (stop bf watch first)
```
