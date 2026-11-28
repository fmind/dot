---
name: openspec
description: "Manage repo openspec/ specs and changes via openspec CLI: initialize repos, author proposals/delta specs/designs/tasks, validate strictly, review, and archive."
license: MIT
metadata:
  kind: task
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/openspec
  created: "2026-11-27"
  updated: "2026-11-28"
---

# OpenSpec

Opt-in technical spec layer for multi-feature or contract-heavy repos: keep `AGENTS.md` as the lean repo constitution, keep `docs/` focused on user experience, and store technical capability specs in `openspec/specs/` plus active change traces in `openspec/changes/`. Skip OpenSpec on small CLIs, libs, scripts, or standalone doc sites, and apply small bug fixes directly.

- **Non-overlapping layers**: stakeholder business outcomes live in opt-in `features/` ([testing/bdd](../python/references/testing/references/bdd.md)); technical `SHALL/MUST` contracts (schemas, status codes, failure modes) live in `openspec/specs/`; change proposals and default mini-ADRs live in `openspec/changes/`; low-level unit/boundary/property tests live in always-on `tests/`. On OpenSpec repos, `openspec/changes/` replaces standalone [feature briefs](../docs/references/spec-prd.md); create `docs/decisions/` ([adr-rfc](../docs/references/adr-rfc.md)) only on demand for rare cross-cutting, hard-to-reverse bets (linked from `design.md`), and keep cross-repo notes in [bf](../bf/SKILL.md).

## Workflow

1. **Opt in and initialize**:
   - Add the opt-in overlay below to `mise.toml` ([tool versions](../mise/references/tool-versions.md)), add `"check:specs"` to `check:local.depends`, add `--exclude-path openspec/changes/archive` to `check:links`, and run `mise lock`.
   - Scaffold `openspec/` without upstream skills and copy [config.yaml](templates/config.yaml) to `openspec/config.yaml` (collaborators without `fmind/dot` can run `openspec init --scope project --profile core --no-animation </dev/null` vetted per [vendor-skills](../agent-harnesses/references/vendor-skills.md)):
     ```bash
     OPENSPEC_TELEMETRY=0 CI=1 openspec init --tools none --no-animation </dev/null
     ```

   ```toml
   [env]
   OPENSPEC_TELEMETRY = "0"

   [tools."github:Fission-AI/OpenSpec"]
   version = "<pinned-version>"
   platforms = { linux-arm64 = { asset_pattern = "openspec-linux-arm64.tar.gz" }, linux-x64 = { asset_pattern = "openspec-linux-x64.tar.gz" }, macos-arm64 = { asset_pattern = "openspec-darwin-arm64.tar.gz" } }

   [tasks."check:specs"]
   description = "Validate OpenSpec specs, active changes, and archived tasks strictly"
   run = ["openspec validate --all --strict --no-interactive", "openspec validate --archived --strict --no-interactive"]
   ```

1. **Propose & plan**:
   - Create a change and load schema instructions (`proposal`, `specs`, `design`, `tasks`):
     ```bash
     openspec new change <change-id>
     openspec status --change <change-id> --json
     openspec instructions proposal --change <change-id> --json
     ```
   - Write `proposal.md`, delta specs (`specs/<cap>/spec.md`), `design.md` (mini-ADR for local choices; link durable ones to `docs/decisions/`), and `tasks.md` (`skip_specs: true` in `.openspec.yaml` for refactors/docs) per [authoring](references/authoring.md).
   - Run `openspec validate <change-id> --type change --strict --no-interactive` and apply risk-gated design review ([subagent](../subagent/SKILL.md)).
1. **Implement & verify**: load `openspec instructions apply --change <change-id> --json`, execute slices, check `- [x]` items, run `mise run all`, and verify completeness against specs.
1. **Archive & finalize**: load `openspec instructions archive --change <change-id> --json`, run `openspec archive -y <change-id>` (`--skip-specs` if no spec changed), replace new `TBD` `## Purpose` (`>= 50` chars), sync `## Examples` and tables if flags/config/limits changed, run `dprint fmt`, and pass `check:specs`.

## Gotchas

- **`--archived` overrides `--all`**: run both validation commands separately in `check:specs`.
- **Use glibc Linux tarballs**: `-musl` binaries link `/lib/ld-musl-*` and fail on Debian/Ubuntu.
- **Close stdin non-interactively**: pass `</dev/null` and `CI=1` to `openspec init` to prevent TTY hangs.
- **Edit new main specs after archive**: brand-new capabilities emit a `TBD` `## Purpose` that fails `--strict` and is never overwritten by later deltas.
- **Never use `--scope global`**: OpenSpec defaults `skillsScope` to `global`, which bypasses chezmoi in `~/.agents/skills/` and fails `dot context --check`; pass `--tools none` (or `--scope project`) and optionally run `openspec config set skillsScope project`.
- **Exclude archives from link/prose checks**: exclude `openspec/changes/archive` in `lychee` and `vale`.
- **Granular, human-first specs**: one single-noun slug per seam (`notes`, `loops`, `network`, `database`; no `-and-` bundles or internal code symbols). Follow [authoring](references/authoring.md): `## Purpose` -> `## Non-goals` -> `## Examples` (snippets or 3–5 box `mermaid` + tables) -> `## Requirements` (`MUST` + `Problem`/`Solution`/optional `Limit(s)` & `Failure` `< 500` chars + terse `WHEN`/`THEN` `#### Scenario:`).
- **Pair with `pytest-bdd`**: match slugs (`openspec/specs/<cap>/spec.md` ↔ `features/<cap>.feature`), keep technical `SHALL`/`MUST` contracts here (linking to `features/<cap>.feature`), and keep business narratives, `Examples:` tables, and `@wip`/`@sla` in Gherkin.

## Documentation

- [OpenSpec documentation](https://openspec.dev/) · [Fission-AI/OpenSpec](https://github.com/Fission-AI/OpenSpec)
- Companions: [docs](../docs/SKILL.md), [github/bootstrap](../github/references/bootstrap.md), [mise](../mise/SKILL.md), [agent-harnesses](../agent-harnesses/references/project-setup.md), [subagent](../subagent/SKILL.md), [bf](../bf/SKILL.md).
