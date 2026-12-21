# Brain Framework Authoring Contracts

Supporting note, view, and loop contracts for [Use Brain Framework](../SKILL.md) (`bf` `40.x`, `bf.yaml` `version: 23`).

## Notes, Frontmatter, and Links

- **Frontmatter (OKF v0.3)**: use YAML 1.2 keys (`type`, `status`, `created`, `updated`, `description`, optional `stale_after`, `superseded_by`, `resource`, `license`, `sources`, `generated`, `verified`, `url`, `links`, opt-in `review_aliases: true` when incoming `entity:`/`aliases:` links should trigger `bf review` `newer_evidence`). Keep action dates in `created:`, not filenames.
- **Reserved computed keys**: never set `id`, `ref`, `source`, `kind`, `text`, `headings`, `tasks`, `sha256`, or `ingested_at`.
- **Actions**: track ad-hoc work as `actions/<slug>.md` or `actions/<slug>/index.md` bundles (`status: open`, mark `done` when finished). Keep private `actions/*/**/{inputs,outputs}` directories at mode `0700` and gitignored.
- **Anchors & links**: separate `#id` heading attributes with spaces (never `?`), and subdivide sections over `~100 lines` or `~8 KiB` with `###` `{#id}` anchors (`bf check` supports `max_section_lines`, `max_section_bytes`, and `citations`).
  - Use pure relative CommonMark prose links (`[Note](../concepts/x.md#sec)`, `[Record](source:id)`, confined relative cross-brain paths; no `bf://`, `{rel=...}`, or `?rel=...`). Cross-brain links and `bf read` target sibling notes only, never sibling `memories/*.jsonl` or action I/O.
  - Use structured `{to, rel}` entries in frontmatter `links:` (unmarked non-record inline prose links default to lateral `rel=related-to`, and incoming structural `owner`/`part-of`/`depends-on` edges do not trigger `bf review` `newer_evidence` staleness on target hubs).
- **Source lineage**: preserve origin URLs (frontmatter `url:` or `links:`), source file paths, or `<source>:<id>` refs by default whenever synthesizing notes from external pages, files, or collected memories so claims stay traceable.
- **Query & read**: `bf query` skips closed `actions/` unless `--all-statuses` (repeatable `-s/--scope`). `bf read` supports `--meta`, `--outline`, `--shallow`, `--link-ids`/`--links`, `--no-urls`, `--match`, `--budget N`, `--max-bytes`, and `--full`.

## Loops, Sources, and Views (`bf.yaml` `version: 23`)

- **Commands**: `run:` takes literal `argv` (`shell=False`); omit only for zero-arg `<dir>/<name>{,.sh,.py}` scripts.
- **Modes & `ingest:`**: cycle loops set `ingest:` (`upsert` | `snapshot` | `{mode, schema, search: exclude}` -> `memories/<loop>.jsonl`, or `false` to opt out of a group default); forbidden with `emit:` or `mode: daemon`. `mode: daemon` runs under `bf watch` only (`bf run` exits `2`) and forbids `when:`, `window:`, `ingest:`, `timeout:`, and `pool:`.
- **Pools, groups & isolation**: `concurrency:` takes `1..32` or `{pool: workers}`. `groups.<name>:` shares `pool`, `timeout`, `active_hours`, `ingest`, `window`, `view`, `env`, `env_from`, `gate`, `gate_timeout`, `network`, and `home` defaults (daemons inherit `view`, `env`, `env_from`, and `home` only). `gate:` runs before `run:` (`10` skips, `75` defers, `0` pipes stdout/stdin); `home: isolated` confines `HOME`/`XDG_*` to `0700` `.bf/state/<loop>/home/`; `network: true` pauses while offline.
- **Sources & views**: declare `bf ingest`-only streams under `sources:`, and read-only allowlists under `views:` (`exclude_attrs` requires `bf view export`, `allow_intents` gates `bf intent propose`).
- **Triggers & exits**: `group:` filters status/run; schedules take `name:` (`BF_SCHEDULE`), `cron:` takes `max_delay:`, events take `cooldown:`, and both take `active_hours: "HH:MM-HH:MM"`. Exit `10` skips (advances cursor); exit `75` defers (holds watermark, backs off silently).
- **Secrets & I/O**: allowlist secrets via `env_from:` (loader, proxy, git, `TMPDIR`, `VIRTUAL_ENV`, `UV_*`, `PIP_*`, `PATH`, `HOME`, and `BF_*` blocked). `stdin` gets events JSONL, `stdout` emits records (optional trailing `{"incomplete": ...}`) or events, `stderr` logs redacted to `logs/<loop>.jsonl` (`last_run` caps at `4 KiB`).
- **Tokens**: `run:` expands `{{brain}}`, `{{loop}}`, `{{state}}`, `{{start}}`, and `{{end}}` (`BF_TRIGGER`, `BF_RUN`, `BF_SCHEDULE`, `BF_CHANGED_REFS` via env).

## Safe Recovery

- Inspect running supervisors with `bf status --watch`; send `SIGUSR1` to wake backoffs. Never hand-edit `memories/*.jsonl` or delete `.bf/state/`.
- Clear dead-letters via `bf state ack <loop>`, store `0600` keys via `bf state kv`, clear errors via `bf state reset <loop> --errors`, and dry-run `reset`/`prune` (preserves `timers.json`/`intents.json`). Rebuild corrupt caches by stopping `bf watch`, removing `.bf/cache/`, and running `bf build`. Soft-delete via `memories/<source>.forgotten`.
