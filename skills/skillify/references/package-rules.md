# Package Rules

Keep discovery compact and load procedures on demand.

## Enforcement

- **`check:skills`**: Checks frontmatter, links, budgets, and prose semicolons, nested parentheses, and middots.
- **Vale**: Enforces `EmDash`, `StatusEmoji`, `MiddotStrip`, `ProseSemicolon`, and `NestedParens`.
- **Loads and triggers**: Use [evaluation](evaluation.md) for usage, budgets, and routing probes.
- **Registration**: Use `dot-skills` for `fmind/dot` contracts and symlinks, and `dot-release` for releases.

## Categories and scope

- **Connector**: Owns auth, queries, outputs, and guardrails for one CLI or API (`gcloud`, `gws`, `sql`).
- **Task**: Owns one workflow (`full-review`, `humanize`, `subagent`), adding `references/` only for distinct modes or schemas.
- **Collection**: Routes a multi-guide domain (`python`, `agent-frameworks`, `agent-harnesses`) sharing prerequisites across sub-tools.
- **Scope (`skills/` vs `.agents/skills/`)**: Default to repo-local, promoting globally for recurring triggers, real deltas, and [budget](#structure-budgets-and-authoring) room.

## Naming and ownership

### Naming and frontmatter kinds

- **Name by kind**: Use CLI or provider for connectors, outcomes for tasks, and domain for collections.
- **Indexed guides**: Put `name` and double-quoted `description` (no parent prefix) in flat `references/<name>.md` for standalone guides or `references/<name>/GUIDE.md` when sibling resource directories exist, synced between `<!-- guides:start -->` and `<!-- guides:end -->`.
- **Plain references**: Keep `references/<topic>.md` and `references/<name>/references/<topic>.md` free of YAML frontmatter.
- **Descriptions (`1–180` chars)**: Lead with actions, triggers, and tools scoped to that branch.

### Boundary seams

- **Prose, channel, visual, commercial**: [calibrate](../../calibrate/SKILL.md), [humanize](../../humanize/SKILL.md), [draft](../../draft/SKILL.md), [write](../../write/SKILL.md), [diagrams-as-code](../../diagrams-as-code/SKILL.md), [proposal](../../proposal/SKILL.md), [finops](../../finops/SKILL.md), [extract](../../extract/SKILL.md).
- **Code, ML, and agents**: [engineering](../../engineering/SKILL.md), [python](../../python/SKILL.md), [go](../../go/SKILL.md), [mlops](../../mlops/SKILL.md), [agent-frameworks](../../agent-frameworks/SKILL.md), [agent-harnesses](../../agent-harnesses/SKILL.md).
- **Docs, spec, and review**: [docs](../../docs/SKILL.md), [spec](../../spec/SKILL.md), [full-review](../../full-review/SKILL.md), [subagent](../../subagent/SKILL.md).

## Structure, budgets, and authoring

### Root layout and frontmatter

- **Single root `SKILL.md`**: Never nest `SKILL.md`, and keep dormant skills outside discovery roots.
- **Minimal frontmatter**: Keep only `name` and `description` (Git owns metadata and `LICENSE` owns licensing).
- **No permission fields**: Never add `allowed-tools`, `compatibility`, or `disable-model-invocation`.

### Token budgets

- **Routers**: Target `~200–500T`, hard-capped `< 1,000T` excluding index and `< 1,200T` total.
- **Procedures and files**: Keep procedures `< 1,200T` and non-template Markdown `< 1,500T` per [evaluation](evaluation.md).
- **Discovery**: Keep `AGENTS.md` plus discovery `< 5,000T` per scope and `supagents` `< 2,000T` per [context budgets](../../dot-cli/references/context.md).

### Authoring deltas

- **Delta only**: Keep non-obvious flags, version quirks, security bounds, scripts, and Fmind defaults, dropping trivia per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).
- **Durability over churn**: Keep tool, runtime, and package versions in lockfiles and templates, using `<version>` placeholders for ad-hoc commands and major-only floors only for breaking generations.
- **Current behavior only**: Describe current expected behavior rather than release-note deltas, pricing tables, promo dates, or live model catalogs.
- **Single-owner preview flags**: Keep temporary CLI preview flags in one owning guide instead of repeating them across skills.
- **Right-size sprawl**: Move deep checklists to `references/`, group `> 8` related repo skills, and apply YAGNI only to unrequested features.

### Plain readability

- **Structure**: Group body sections into `###` subsections of 2 to 5 bullets each.
- **Sentences**: Use 1 short sentence per paragraph and bullet, with zero semicolons, middots, em dashes, or nested parens.
- **Commands**: Put runnable commands in fenced blocks or 2-column tables, reserve backticks for literals, and label optional lines with `#`.
- **Links**: List doc links one per bullet and link live sources instead of copying configs.

## Promotion and portability

### 1. Isolate dependencies

- **Portable assets**: Use self-contained templates, stdlib `python3 -I` scripts (`3.10+`), PEP 723 `uv` scripts, and upstream links.

### 2. Move and verify

- **Relocate cleanly**: Move to `<name>/`, update `name` and links, delete the old file, and wire links via `dot-skills`.
- **Validate**: Run the check below and follow [evaluation](evaluation.md).

```bash
mise run check:skills
```
