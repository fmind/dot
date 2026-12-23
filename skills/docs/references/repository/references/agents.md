# AGENTS.md Guidance

Split instructions cleanly across global persona for personal defaults, project `AGENTS.md` for repo invariants, and skills for reusable procedures.

Lead rules with `**<2-6 word rule>**: <detail>`, while reference lists may lead with a path or name.

## Global persona

1. **Ground in real corrections**: Derive rules from explicit user requests and repeated corrections, never assistant suggestions or private transcript dumps.
1. **Keep cross-cutting standards**: Put communication, autonomy, security, taste, and done criteria in global instructions while leaving tool manuals in skills.
1. **Eliminate friction**: Replace rigid blanket rules with concrete decision criteria and move procedures to owning skills with routing cues.
1. **Dry-run scenarios**: Verify small fixes on dirty trees, read-only reviews, authorized releases, blocked gates, and stop requests each yield an unambiguous action.

## Project instructions

Keep project `AGENTS.md` as one shared, future-proof constitution targeting under 1,000 tokens (smell above 1,200), never duplicating it into host-specific files.

### Structure (four parts)

1. **Intro paragraph**: Write 1 to 2 sentences stating what the project does, who it serves, and its north star, adding subtree scope for nested `AGENTS.md`.
1. **`## Principles`**: Record durable architectural, UX, and safety invariants without hard-coding library lists, language versions, file counts, or internal symbols.
   - Group multi-domain repos into short `###` subsections, or reference a tenet rule such as never trading away P0 defects per [balancing](../../../../subagent/references/balancing.md).
1. **`## Commands`**: List verified safe local commands using `mise` task names, keeping deploys and multi-step releases separate in `.agents/skills/`.
1. **`## Layout`**: Provide a concise top-level router naming core directories, test and privacy boundaries, and active policy owners like `README.md`, `SECURITY.md`, or `<owner>/.github` defaults.
   - Exclude file-by-file inventories, runtime endpoint specs, and retired-feature tombstones.
   - Route reusable workflows to `.agents/skills/`, grouping more than 8 related repo skills under a collection skill with `references/`.
   - Route user guides to `docs/`, durable decisions to `docs/decisions/`, and behavioral specs to stack-native acceptance tests like Go `claim_*_test.go` or Python `tests/claims/`.

### Verify and prune

- **Keep prose scannable**: Write one short sentence per line and delete copied global rules or nonexistent tasks.
- **Add gotchas sparingly**: Add `## Gotchas` only for sharp, non-obvious repo footguns.
- **Run local gates**: Test listed safe commands, check context budgets, and run link and format checks.

```bash
dot context --check
```
