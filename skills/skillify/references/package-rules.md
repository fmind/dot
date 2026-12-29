# Package Rules

Keep discovery compact and load procedures on demand ([spec](https://agentskills.io/specification)).

## Enforcement

- **`check:agents`**: Runs `TestSkillContracts`, `supagents build --strict --dry-run`, offline `lychee`, and `vale`.
- **Vale**: Enforces `EmDash`, `MiddotStrip`, `ProseSemicolon`, and `NestedParens`.
- **Links and releases**: Use `dot-skills` for `fmind/dot` links and `dot-release` for releases.

## Categories and scope

- **Connector**: Wraps one CLI or API (`gcloud`, `gws`, `sql`).
- **Task / Collection**: Task owns one workflow (`humanize`, `subagent`, `skillify`), and Collection routes a domain (`python`, `agent-frameworks`, `agent-harnesses`).
- **Scope (`skills/` vs `.agents/skills/`)**: Default to repo-local, promoting globally only for recurring triggers and real deltas.

## Naming and boundary seams

- **Indexed guides**: Put `name` and `description` (`1-180` chars, no parent prefix, no volatile versions) in `references/<name>.md` or `references/<name>/GUIDE.md`.
- **Flat dirs**: Flatten single-file dirs to `references/<name>.md` and keep siblings flat under `references/<name>/`.
- **Resource dirs**: Allow only `assets/`, `references/`, `scripts/`, and `templates/` with zero empty dirs, symlinks, or executables outside `scripts/`.
- **Reachability**: Link every resource from `SKILL.md` directly or transitively, and use `## References` (never `## Task guides`) inside guides.
- **Indexes and refs**: Keep `<!-- guides:start -->` / `<!-- guides:end -->` synced, and keep non-indexed refs frontmatter-free.
- **Prose seams**: [humanize](../../humanize/SKILL.md) owns voice, [write/draft](../../write/references/draft.md) checks layout, and [write](../../write/SKILL.md) builds deliverables.
- **Code seams**: [engineering](../../engineering/SKILL.md) owns contracts and gates, and [subagent](../../subagent/SKILL.md) owns adversarial reviewers.

## Structure, budgets, and authoring

- **Minimal root**: Single root `SKILL.md` with only `name` and `description` (no `allowed-tools`, `compatibility`, or `disable-model-invocation`).
- **Hard ceilings**: Routers target `~200-500T` (`< 1,000T` excl. index), `SKILL.md < 1,200T`, and non-template `references/**/*.md < 1,500T` (`skill_contracts_test.go`).
- **Discovery ceilings**: Keep `AGENTS.md` + discovery `< 5,000T` per scope and `supagents < 2,000T` per [context](../../dot-cli/references/context.md).
- **Delta only**: Keep non-obvious flags, quirks, security bounds, scripts, and Fmind defaults, dropping trivia per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).
- **No paraphrasing**: Never mirror `--help`, active linter configs, or companion templates. Link the owner and record deltas or gotchas only.
- **Link sections**: Keep `## Documentation` only on `SKILL.md` routers for companion internal links. Omit it in `references/**/*.md` and inline rare URLs where used.
- **Vendor-skill notes**: Centralize upstream bundle and collision policies in [vendor-skills](../../agent-harnesses/references/vendor-skills.md) instead of repeating `## Official Skills` blocks.
- **Durability over churn**: Keep versions in lockfiles and templates, avoiding `vX.Y.Z`, `==X.Y`, `@X.Y`, model IDs, or price units in prose (CI regex gate).
- **Line density**: Keep prose lines at or below `170` visible characters (CI gate), excluding tables, HTML comments, and fenced code blocks.
- **Plain readability**: Use `###` subsections of 2-5 one-sentence bullets with fenced commands and one doc link per bullet.

## Evaluation and probes

```bash
dot context --source . --project . --details --check
```

- **Trim or merge**: Cut model-known basics in high-token skills, inspect overlapping triggers, and move deep edge cases out of over-budget files.
- **Demote thin siblings**: Fold them into plain `references/` notes or `.agents/skills/` to save discovery budget.
- **4-probe matrix**: Before adding, merging, or overhauling skills, run isolated probes covering:

| Probe                   | Prompt shape                                                                 | Pass condition                                  |
| ----------------------- | ---------------------------------------------------------------------------- | ----------------------------------------------- |
| Direct trigger          | Matches `description` wording naturally                                      | Target skill loads and runs end to end          |
| Neighbor disambiguation | Sits near adjacent owner (`draft` vs `write`, `docs` vs `humanize`)          | Correct owner wins without loading the neighbor |
| Negative control        | Generic task needing no specialized skill                                    | Zero false skill loads                          |
| Major overhaul          | `12-20` explicit, implicit, neighbor, and no-skill probes on live toolchains | Unavailable host checks noted separately        |

## Promotion and portability

- **First-party helpers**: Put reusable stateful helpers with retries, MIME, or read-back checks under `dot tool <domain> <action>` (`github`, `go`, `gws`, `mise`).
- **Portable scripts**: Keep math, SVG, and bundling helpers as `python3 -I` or PEP 723 `uv` scripts under `scripts/` or `templates/` with zero `dot` dependency.
- **Verify**: Relocate cleanly, update links, wire symlinks via `dot-skills`, and run `mise run check:agents`.
