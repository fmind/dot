# Brain Framework Authoring Contracts

Supporting note and loop contracts for [Use Brain Framework](../SKILL.md) (`bf` `36.x`, `bf.yaml` `version: 20`).

## Notes, Frontmatter, and Links

- **Frontmatter**: use YAML 1.2 keys (`type`, `status`, `created`, `updated`, `description`, optional `url`, `links`, `stale_after`, `review_aliases: false` on hub notes). Keep action dates in `created:`, not filenames.
- **Reserved computed keys**: never set `id`, `ref`, `source`, `kind`, `text`, `headings`, `tasks`, `sha256`, or `ingested_at`.
- **Actions**: track ad-hoc work as `actions/<slug>.md` or `actions/<slug>/index.md` bundles (`status: open`, mark `done` when finished).
- **Anchors & links**: separate `#id` heading attributes with spaces (never `?`). Subdivide sections over `~100 lines` or `~8 KiB` with `###` `{#id}` anchors so targeted reads stay small. Link via relative paths, `<source>:<id>`, or declared `bf://` URIs using `{rel=...}` in Markdown prose and `?rel=...` or `{to, meta}` in frontmatter `links:` (`rel=related-to` marks lateral cross-references that never trigger `bf review` `newer_evidence` staleness).
- **Source lineage**: preserve origin URLs (frontmatter `url:` or `links:`), source file paths, or `<source>:<id>` refs by default whenever synthesizing notes from external pages, files, or collected memories so claims stay traceable.
- **Query flags**: `bf query "terms"` supports `--kind note|memory`, `-s/--scope`, `--type`, `--status`, `--tag`, `--since`, `--links-to`, `--exclude`, `--all-sources` (for `search.exclude` / `ingest.search: exclude` feeds), and `--format json|jsonl|text`.

## Loops (`bf.yaml` `version: 20`)

- **Command execution**: `run:` takes literal `argv` arrays (`shell=False`, no pipes). Omit `run:` only for zero-arg scripts at `<dir>/<name>{,.sh,.py}`.
- **Cycle vs daemon modes**: declare `ingest:` explicitly on cycle loops (`upsert` | `snapshot` | `{mode, source, schema, search: exclude}`). It is forbidden with `emit:` or `mode: daemon`. `mode: daemon` runs only under `bf watch` (`bf run` exits `2`) and forbids `when:`, `window:`, `ingest:`, `timeout:`, and `pool:`.
- **Secret isolation**: allowlist secrets per loop via `env_from:` (loader, proxy, git, `UV_*`, `PIP_*`, `PATH`, `HOME`, and `BF_*` keys are blocked).
- **Two-stream I/O**: `stdin` receives matched event JSONL, `stdout` emits JSONL records (`ingest:`, with an optional trailing `{"incomplete": true | {"missed": N}}` on partial runs, while `null` is rejected) or events (`emit:`), and `stderr` writes redacted logs to `logs/<loop>.jsonl`. `loop.succeeded` appends to `events.jsonl` only when subscribed (every run still logs to `logs/<loop>.jsonl`), and `last_run` caps at `4 KiB`.
- **Template tokens**: `run:` expands `{{brain}}`, `{{loop}}`, `{{state}}`, `{{start}}`, `{{end}}`, `{{trigger}}`, and `{{run}}`.

## Safe Recovery

- Observe a running supervisor with read-only `bf status --watch` (never start a second `bf watch`). Send `SIGUSR1` to wake sleeping daemon backoffs and retry failed scheduled loops immediately.
- Report `failed` loops from `bf status` and `problems` from `bf check`. Never hand-edit or delete `memories/*.jsonl` to silence errors.
- Preview `bf state reset <loop> --dry-run` or `bf state prune --dry-run` before clearing stuck cursors or orphaned artifacts.
- Rebuild a corrupt cache by stopping `bf watch`, deleting only `.bf/cache/` (never `.bf/state/`), then running `bf build`. Soft-delete records via `memories/<source>.forgotten` rather than `--allow-removal`.
