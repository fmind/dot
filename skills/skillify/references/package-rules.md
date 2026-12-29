# Package Rules

Keep discovery compact and load procedures on demand.

## Enforcement

- **`check:skills`**: Runs `skill-contracts`, offline `lychee`, `supagents build --strict --dry-run`, and `vale`.
- **Vale**: Enforces `EmDash`, `StatusEmoji`, `MiddotStrip`, `ProseSemicolon`, and `NestedParens`.
- **Loads and registration**: Use [evaluation](evaluation.md) for usage probes, `dot-skills` for `fmind/dot` links, and `dot-release` for releases.

## Categories and scope

- **Connector**: Owns auth, queries, outputs, and guardrails for one CLI or API (`gcloud`, `gws`, `sql`).
- **Task**: Owns one workflow (`humanize`, `subagent`, `skillify`), adding `references/` only for distinct modes or schemas.
- **Collection**: Routes a multi-guide domain (`python`, `agent-frameworks`, `agent-harnesses`).
- **Scope (`skills/` vs `.agents/skills/`)**: Default to repo-local, promoting globally only for recurring triggers and real deltas.

## Naming and boundary seams

- **Indexed guides**: Put `name` and `description` (`1-180` chars, no parent prefix, no volatile versions) in `references/<name>.md` or `references/<name>/GUIDE.md`.
- **Flat multi-file guides**: Flatten single-file dirs to `references/<name>.md` and keep sibling refs at `references/<name>/<file>.md` (never nested `references/<name>/references/`).
- **Empty dirs and resources**: Keep only `assets/`, `references/`, `scripts/`, and `templates/` with zero empty dirs, symlinks, or executables outside `scripts/`.
- **Reachability**: Link every resource file from `SKILL.md` directly or transitively, and use `## References` (never `## Task guides`) inside reference guides.
- **Guide index sync**: Keep indexed guides synced between `<!-- guides:start -->` and `<!-- guides:end -->`.
- **Plain references**: Keep supporting `references/*.md` free of YAML frontmatter.
- **Prose vs channel**: [humanize](../../humanize/SKILL.md) owns voice and craft, [write/draft](../../write/references/draft.md) validates story/layout, and [write](../../write/SKILL.md) produces final deliverables.
- **Code vs review**: [engineering](../../engineering/SKILL.md) owns cross-language contracts and gates, and [subagent](../../subagent/SKILL.md) owns adversarial reviewer roles.

## Structure, budgets, and authoring

### Layout and token ceilings

- **Minimal root**: Single root `SKILL.md` with only `name` and `description` (no `allowed-tools`, `compatibility`, or `disable-model-invocation`).
- **Hard ceilings (`dot/cmd/tasks/skill_resources.go`)**: Routers target `~200-500T` (`< 1,000T` excl. index), `SKILL.md < 1,200T`, non-template `references/**/*.md < 1,500T`.
- **Discovery ceilings**: Keep `AGENTS.md` + discovery `< 5,000T` per scope and `supagents < 2,000T` per [context](../../dot-cli/references/context.md).

### Authoring deltas and readability

- **Delta only**: Keep non-obvious flags, quirks, security bounds, scripts, and Fmind defaults, dropping trivia per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).
- **Durability over churn**: Keep versions in lockfiles and templates, avoiding `vX.Y.Z`, `==X.Y`, `@X.Y`, model IDs, or price units in prose (CI regex gate).
- **Line density**: Keep prose lines at or below `220` visible characters (CI gate), excluding tables, HTML comments, and fenced code blocks.
- **Plain readability**: Use `###` subsections of 2-5 one-sentence bullets (zero semicolons, middots, em dashes, or nested parens), fenced commands, and one doc link per bullet.

## Promotion and portability

- **First-party helpers**: Put reusable stateful helpers with retries, MIME, or read-back checks under `dot tool <domain> <action>` (`github`, `go`, `gws`, `mise`).
- **Portable scripts**: Keep deterministic math, SVG, and bundling helpers as self-contained `python3 -I` scripts (`3.10+`) or PEP 723 `uv` scripts under `scripts/` or `templates/` without depending on `dot`.
- **Verify**: Relocate cleanly, update links, wire symlinks via `dot-skills`, and run `mise run check:skills`.
