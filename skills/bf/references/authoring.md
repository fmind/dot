# Brain Framework Authoring Contracts

Supporting note, view, and loop contracts for [Use Brain Framework](../SKILL.md) (`bf` `39.x`, `bf.yaml` `version: 22`).

## Notes, Frontmatter, and Links

- **Frontmatter (OKF v0.3)**: use YAML 1.2 keys (`type`, `status`, `created`, `updated`, `description`, optional `stale_after`, `superseded_by`, `resource`, `license`, `sources`, `generated`, `verified`, `url`, `links`, opt-in `review_aliases: true` when incoming `entity:`/`aliases:` links should trigger `bf review` `newer_evidence`). Keep action dates in `created:`, not filenames.
- **Reserved computed keys**: never set `id`, `ref`, `source`, `kind`, `text`, `headings`, `tasks`, `sha256`, or `ingested_at`.
- **Actions**: track ad-hoc work as `actions/<slug>.md` or `actions/<slug>/index.md` bundles (`status: open`, mark `done` when finished). Keep private `actions/*/**/{inputs,outputs}` directories at mode `0700` and gitignored.
- **Anchors & links**: separate `#id` heading attributes with spaces (never `?`), and subdivide sections over `~100 lines` or `~8 KiB` with `###` `{#id}` anchors (`bf check` supports `max_section_lines`, `max_section_bytes`, and `citations`).
  - Use pure relative CommonMark prose links (`[Note](../concepts/x.md#sec)`, `[Record](source:id)`, confined relative cross-brain paths; no `bf://`, `{rel=...}`, or `?rel=...`). Cross-brain links and `bf read` target sibling notes only, never sibling `memories/*.jsonl` or action I/O.
  - Use structured `{to, rel}` entries in frontmatter `links:` (unmarked non-record inline prose links default to lateral `rel=related-to`, and incoming structural `owner`/`part-of`/`depends-on` edges do not trigger `bf review` `newer_evidence` staleness on target hubs).
- **Source lineage**: preserve origin URLs (frontmatter `url:` or `links:`), source file paths, or `<source>:<id>` refs by default whenever synthesizing notes from external pages, files, or collected memories so claims stay traceable.
- **Query & read flags**: `bf query "terms"` excludes closed (`done`/`cancelled`) `actions/` by default and supports `--kind note|memory`, repeatable `-s/--scope` (up to `100`), `--type`, `--status`, `--all-statuses`, `--tag`, `--since`, `--until`, `--links-to`, `--exclude`, `--all-sources`, `--view NAME`, and `-f/--format json|jsonl|text`. `bf read` supports `--meta` (frontmatter and trust tier only), `--outline`, `--shallow` (skip child subheadings with sizes), `--link-ids`, `--links SPEC` (`all` or `1,4,10-12`), `--no-urls`, `--match QUERY`, `--max-bytes N`, and `--full` (compact JSON omits `headings`, `links`, `tasks`, `sources`, `sha256`).

## Loops, Sources, and Views (`bf.yaml` `version: 22`)

- **Command execution**: `run:` takes literal `argv` arrays (`shell=False`, no pipes). Omit `run:` only for zero-arg scripts at `<dir>/<name>{,.sh,.py}`.
- **Cycle vs daemon modes**: declare `ingest:` explicitly on cycle loops (`upsert` | `snapshot` | `{mode, schema, search: exclude}`, always writing `memories/<loop>.jsonl`); it is forbidden with `emit:` or `mode: daemon`.
  - `mode: daemon` runs only under `bf watch` (`bf run` exits `2`) and forbids `when:`, `window:`, `ingest:`, `timeout:`, and `pool:`.
- **Pools, external sources, and views**: `concurrency:` pools accept integer workers (`1..32`) or `{workers?: 1..32, timeout?: Duration, active_hours?: "HH:MM-HH:MM", env_from?: [VAR, ...]}` inherited by cycle loops declaring `pool: <name>` (unioned with loop-level `env_from:`; unpooled and daemon loops stay isolated).
  - Declare `bf ingest`-only memory streams under `sources:` (`{description?, schema?, search?: exclude}`), and named read-only allowlists under `views:` (`{description?, notes?, sources?, exclude_attrs?}`) enforced fail-closed by `--view NAME`, `BF_VIEW`, or `loops.<name>.view`. Use `bf view export <VIEW> <DEST>` to materialize a standalone scrubbed, indexed projection.
- **Groups, triggers & exit codes**: optional `group:` filters `bf status --loops --group <G>` and `bf run --group <G> [--due|--failed]`; schedule triggers accept `name:` (`BF_SCHEDULE`); event triggers accept `cooldown:` (`1s..7d`). Loop scripts exiting `10` report `skipped` (increments `skips`, advances cursors silently); exit `75` reports `deferred` (holds watermarks, backs off silently, surfaces `overdue` if stuck past its grace window).
- **Secret isolation**: allowlist secrets per loop via `env_from:` (loader, proxy, git, `TMPDIR`, `VIRTUAL_ENV`, `UV_*`, `PIP_*`, `PATH`, `HOME`, and `BF_*` keys are blocked).
- **Two-stream I/O**: `stdin` receives matched event JSONL, `stdout` emits JSONL records (`ingest:`, with optional trailing `{"incomplete": true | {"missed": N}}`; `null` rejected) or events (`emit:`), and `stderr` writes redacted logs to `logs/<loop>.jsonl`.
  - `loop.succeeded` appends to `events.jsonl` only when subscribed (every run still logs to `logs/<loop>.jsonl`), and `last_run` caps at `4 KiB`.
- **Template tokens**: `run:` expands `{{brain}}`, `{{loop}}`, `{{state}}`, `{{start}}`, and `{{end}}` (`BF_TRIGGER` and `BF_RUN` arrive via environment variables).

## Safe Recovery

- Observe a running supervisor with read-only `bf status --watch` (never start a second `bf watch`). Send `SIGUSR1` to wake sleeping daemon backoffs and retry failed scheduled loops immediately.
- Report `failed` loops from `bf status`, inspect redacted logs via `bf logs <loop> --errors -f text`, and check `problems` from `bf check`. Never hand-edit or delete `memories/*.jsonl` to silence errors.
- Clear dead-letter counters with `bf state ack <loop>`, clear failure/backoff/lag state without wiping cursors or history via `bf state reset <loop> --errors`, and preview `bf state reset <loop> --dry-run` or `bf state prune --dry-run` before clearing cursors or orphaned artifacts.
- Rebuild a corrupt cache by stopping `bf watch`, deleting only `.bf/cache/` (never `.bf/state/`), then running `bf build`. Soft-delete records via `memories/<source>.forgotten` rather than `--allow-removal`.
