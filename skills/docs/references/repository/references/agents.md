# AGENTS.md Guidance

Split instructions cleanly: global persona for personal defaults, project `AGENTS.md` for repo invariants, and skills for reusable procedures. Lead rules with `**<2–6 word rule>**: <detail>` stating the rule (reference lists may lead with path/name).

## Global persona

1. **Ground in real corrections**: derive rules from explicit user requests and repeated corrections, never assistant suggestions or private transcript dumps.
1. **Keep cross-cutting standards**: communication, autonomy, security, taste, and done criteria belong here. Tool manuals belong in skills.
1. **Eliminate friction**: replace rigid blanket rules that cause needless questions or unsafe shortcuts with concrete decision criteria, and move procedures to owning skills with routing cues.
1. **Dry-run scenarios**: verify small fixes on dirty trees, read-only reviews, authorized releases, blocked gates, and stop requests each yield an unambiguous action.

## Project instructions

Treat project `AGENTS.md` as a short, future-proof constitution (`< 1,000` tokens target, smell above `1,200`) in one shared file (never duplicating into host-specific files), structured in four parts:

1. **Intro paragraph**: 1-2 sentences stating what the project does, who it serves, and its north star (plus subtree scope for nested `AGENTS.md`).
1. **`## Principles`**: durable architectural, UX, and safety principles that guide evolution without hard-coding library lists, language versions, exact file counts, or internal code symbols (group multi-domain repos into short `###` subsections).
   - `P0` defects never trade away, and the coordinator balances cross-lens trade-offs via the five tenets (`Simple`, `Secure`, `Solid`, `Supportive`, `Skeptical`; see [balancing](../../../../subagent/references/balancing.md)).
1. **`## Commands`**: verified safe local commands (focused test, format, full gate, codegen via `mise` task names). Separate local gates from deploys or releases (put multi-step releases in a repo skill under `.agents/skills/`).
1. **`## Layout`**: concise top-level router naming core directories, test/privacy boundaries, and active policy owners (`README.md`, optional local `SECURITY.md`, or `<owner>/.github` defaults).
   - Exclude file-by-file inventories, runtime endpoint/limit specs, and retired-feature tombstones.
   - Route reusable workflows to `.agents/skills/` (grouping `> 8` related repo skills under a `collection` skill with `references/`).
   - Route user guides to `docs/`, durable decisions to `docs/decisions/`, and executable behavioral specs to stack-native acceptance tests (such as `tests/claims/` in Python).
1. **Verify & prune**: write short, single-idea bullets (one line per sentence or bullet for readability), test safe commands, run `dot context --check` and link/format checks, and delete copied global rules or nonexistent tasks. Add `## Gotchas` only for sharp, non-obvious repo footguns.
