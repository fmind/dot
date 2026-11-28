# AGENTS.md Guidance

Split instructions cleanly: global persona for personal defaults, project `AGENTS.md` for repo invariants, and skills for reusable procedures. Lead rules with `**<2–6 word rule>**: <detail>` stating the rule (reference lists may lead with path/name).

## Global persona

1. **Ground in real corrections**: derive rules from explicit user requests and repeated corrections, never assistant suggestions or private transcript dumps.
1. **Keep cross-cutting standards**: communication, autonomy, security, taste, and done criteria belong here; tool manuals belong in skills.
1. **Eliminate friction**: replace rigid blanket rules that cause needless questions or unsafe shortcuts with concrete decision criteria, and move procedures to owning skills with routing cues.
1. **Dry-run scenarios**: verify small fixes on dirty trees, read-only reviews, authorized releases, blocked gates, and stop requests each yield an unambiguous action.

## Project instructions

Treat project `AGENTS.md` as a short constitution (`< 1,000` tokens target; smell above `1,200`), giving agents only what differs from global defaults in one file (never duplicating into host-specific files):

1. **State scope & stack**: 1-sentence purpose, stack, link to `README.md` setup, and subtree scope for nested `AGENTS.md`.
1. **Declare project priorities (optional)**: when a repo has explicit trade-off tensions, add a concise `## Priorities` order (axes: `Security`, `UX`, `Stability`, `Simplicity`, `Performance`, `Cost`, `Speed`) plus risk tier/non-goals so the coordinator balances design choices and competing `fmind-review-*` `P1` findings consistently (`P0` defects never trade away; reviewers ignore `Priorities`). Starter profiles:
   - _Product app_: `UX >= Security > Stability > Simplicity > Cost`
   - _CLI / library_: `Simplicity >= UX > Stability > Security > Cost`
   - _Regulated / infra platform_: `Security > Stability > Simplicity > Cost > UX`
   - _Prototype / spike_: `Speed >= UX > Simplicity > Stability`
1. **List verified commands**: install, focused check/test, full gate, build, and watch (`mise` task names), separating local gates from deploy/release commands.
1. **Keep lanes clean & readable**: write short, single-idea bullets (no paragraph dumps). Capture only always-on invariants, generated files/locks, privacy boundaries, and top-level directories, never file-by-file module inventories, runtime endpoint/limit specs, or retired-feature tombstones (git and `CHANGELOG.md` own history unless an active footgun remains). Route reusable workflows to `.agents/skills/` (grouping `> 8` related repo skills under a `collection` skill with `references/`), user experience guides to `docs/`, and technical specs plus feature decisions to opt-in `openspec/`.
1. **Verify & prune**: test safe commands, run `dot context --check`, run link/format checks, and delete copied global rules or nonexistent tasks.
