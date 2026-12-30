# Package Rules

Keep discovery compact and load procedures on demand ([spec](https://agentskills.io/specification)).

## Categories and Scope

- **Connector**: Wraps one CLI or API (`gcloud`, `gws`, `sql`).
- **Task**: Owns one workflow (`humanize`, `subagent`, `skillify`).
- **Collection**: Routes a domain (`go`, `python`, `agent-frameworks`, `agent-harnesses`).
- **Scope (`skills/` vs `.agents/skills/`)**: Default to repo-local, promoting globally only for recurring triggers and real deltas.
- **Domain seams**: [humanize](../../humanize/SKILL.md) owns voice, [write](../../write/SKILL.md) owns Workspace deliverables, [engineering](../../engineering/SKILL.md) owns contracts and gates, and [subagent](../../subagent/SKILL.md) owns adversarial reviewers.

## Structure & Authoring

- **Minimal root**: Single root `SKILL.md` with only `name` and `description` (`1-180` chars, capability phrasing without listing subcommands or volatile versions).
- **Flat layout**: Put indexed guides at `references/<name>.md` or `references/<name>/GUIDE.md`, and keep `templates/` unified at `<skill>/templates/`.
- **Reachable refs**: Link every resource transitively from `SKILL.md`, and keep non-indexed refs frontmatter-free.
- **Discovery budgets**: Stay within global and project discovery limits per [context](../../dot-cli/references/context.md) and the repository's skill contract tests.
- **Delta only**: Keep non-obvious flags, quirks, security bounds, and core templates.
- Drop textbook trivia and upstream `--help`, linter-rule, or task-catalog mirrors.
- **Durability over churn**: Keep skill templates structure-only so routine releases never force doc churn.
- Use latest selectors, major action tags, and empty plugin lists with bootstrap lock commands.
- **Link sections**: Keep `## Documentation` only on `SKILL.md` routers for companion internal links, omitting it in `references/**/*.md`.
- **Vendor-skill notes**: Centralize upstream bundle and collision policies in [vendor-skills](../../agent-harnesses/references/vendor-skills.md).
- **Portable scripts and templates**: Keep all `scripts/` and `templates/` free of `dot` CLI dependencies, putting stateful cross-project helpers in `dot tool`.
- **Plain readability**: Use concise one-sentence bullets under `###` subsections with fenced commands and clean prose (zero emojis, em dashes, or semicolons).

## Evaluation and Probes

- **Trim or merge**: Cut model-known basics in high-token skills, inspect overlapping triggers, and fold thin siblings into plain `references/` notes.
- **4-probe matrix**: Before adding, merging, or overhauling skills, run isolated probes covering:

| Probe                   | Prompt shape                                                                 | Pass condition                                  |
| ----------------------- | ---------------------------------------------------------------------------- | ----------------------------------------------- |
| Direct trigger          | Matches `description` wording naturally                                      | Target skill loads and runs end to end          |
| Neighbor disambiguation | Sits near adjacent owner (`docs` vs `humanize`, `go` vs `engineering`)       | Correct owner wins without loading the neighbor |
| Negative control        | Generic task needing no specialized skill                                    | Zero false skill loads                          |
| Major overhaul          | `12-20` explicit, implicit, neighbor, and no-skill probes on live toolchains | Unavailable host checks noted separately        |
