# Package Rules

Keep discovery compact and load procedures on demand. `check:skills` checks schemas and links, while [evaluation](evaluation.md) measures loads, budgets, and triggers. For `fmind/dot` registration, symlinks, and releases, see `dot-skills`.

## Categories and scope

- **Connector**: single CLI/API boundary (e.g., `gcloud`, `gws`, `sql`) owning auth, bounded queries, output formats, and guardrails so task skills link instead of duplicating.
- **Task**: cross-project workflow (e.g., `full-review`, `humanize`, `subagent`). Keep it self-contained unless distinct modes or long schemas warrant `references/`.
- **Collection**: multi-guide domain router (e.g., `python`, `agent-frameworks`, `agent-harnesses`) owning shared prerequisites across distinct sub-tools. Use a connector for one CLI/API and a collection when distinct guides share a domain.
- **Scope (`skills/` vs `.agents/skills/`)**: promote globally only for recurring triggers, non-trivial deltas beyond public docs, and room under [budgets](#structure-budgets-and-authoring). Default to repo-local first.

## Naming and ownership

- **Name by kind**: use CLI/provider for connectors, outcomes/artifacts for tasks, and domain for collections. Drop redundant aliases.
- **Indexed guides vs plain references**:
  - _Indexed sub-guides_ (`references/<name>.md` or `references/<name>/GUIDE.md`): strictly `name` and double-quoted `description` in YAML frontmatter (no parent prefix), synced between `<!-- guides:start -->` and `<!-- guides:end -->` in `SKILL.md`.
  - _Supporting files_ (`references/<topic>.md` or `references/<name>/references/<topic>.md`): plain Markdown, no YAML frontmatter.
- **Action-led descriptions (1–180 chars)**: open with work performed plus triggers/tools, and scope guide descriptions to their branch.
- **Boundary seams**:
  - **Prose / channel / visual / commercial**: [calibrate](../../calibrate/SKILL.md), [humanize](../../humanize/SKILL.md), [draft](../../draft/SKILL.md), [write](../../write/SKILL.md), [diagrams-as-code](../../diagrams-as-code/SKILL.md), [proposal](../../proposal/SKILL.md), [finops](../../finops/SKILL.md), [extract](../../extract/SKILL.md).
  - **Code / ML / agents**: [python](../../python/SKILL.md), [mlops](../../mlops/SKILL.md), [agent-frameworks](../../agent-frameworks/SKILL.md), [agent-harnesses](../../agent-harnesses/SKILL.md).
  - **Docs / spec / review**: [docs](../../docs/SKILL.md), [spec](../../spec/SKILL.md), [full-review](../../full-review/SKILL.md), [subagent](../../subagent/SKILL.md).

## Structure, budgets, and authoring

- **Single root `SKILL.md`**: never nest `SKILL.md`, and keep dormant skills outside discovery roots. Keep frontmatter strictly to `name` and `description` (plus `compatibility` only when runtime requirements need it; Git owns dates, author, source, and repo `LICENSE` owns licensing).
- **No frontmatter permissions**: `agy` honors `disable-model-invocation: true` to hide skills from prompt discovery, but frontmatter is never a security boundary (never rely on `allowed-tools` or `disable-model-invocation` for permissions).
- **Token budgets**:
  - Target `~200-500` tokens for collection routers excluding the generated guide index (`< 1,000` total), `< 1,200` for procedures, and strictly `< 1,500` for every non-template Markdown file ([evaluation](evaluation.md)).
  - `check:skills` hard-enforces discovery ceilings (`< 5,000` per scope for `AGENTS.md` + skill discovery, `< 2,000` for `supagents`; see [context budgets](../../dot-cli/references/context.md)).
- **Authoring deltas**:
  - Keep only non-obvious flags, version quirks, security bounds, validation scripts, and Fmind defaults; drop stdlib trivia and vendor dumps ([vendor-skills](../../agent-harnesses/references/vendor-skills.md)).
  - Push deep checklists into `references/`, group `> 8` related repo skills under one collection, and keep YAGNI strictly to unrequested features without weakening verification.
- **Plain readability**:
  - Split multi-action workflows into `### 1. Step` headings with 2 to 4 short, single-level plain-English bullets (one idea per line, zero semicolons or nested parentheses).
  - For collection routers with no linear procedure, use short single-level routing bullets instead of artificial numbered steps.
  - Isolate runnable commands into fenced code blocks below each step (or a 2-column table for lookup mappings), label optional or recovery commands with a short `#` comment, and reserve backticks for literal commands, flags, or exact paths rather than ordinary concepts.
  - List documentation links as separate bullets rather than `·`-packed one-liners, and link canonical source files instead of copying live config inventories.

## Promotion and portability

1. **Isolate dependencies**: self-contained templates, Python `3.10+` stdlib `python3 -I` scripts, PEP 723 `uv` scripts, and upstream links.
1. **Move cleanly**: relocate to `<name>/`, update frontmatter `name` if renamed, fix links, delete the old file, wire global links via `dot-skills`, and verify with `mise run check:skills` and [evaluation](evaluation.md).
