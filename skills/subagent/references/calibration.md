# Seeded-Defect Reviewer Calibration

Verify in a **fresh session** that a reviewer supagent catches target defect classes, cites `rule: <Rubric #N | doc:line>`, passes clean controls without nitpicking, and fails closed (`VERDICT: BLOCK`) on unreadable primary targets under the production `VERDICT / SUMMARY / FINDINGS / DELETIONS / UNVERIFIED` contract. Run **1 paired probe** (seeded defect + clean control) for routine prompt edits. Reserve `>= 3` paired trials ([agent evaluation](../../agent-frameworks/references/evaluation/GUIDE.md)) as an optional stability check for major rewrites or on request.

## Calibration Matrix

Create synthetic fixtures inside a clean `/var/tmp` sandbox directory (never customer data in public repos) so fixture files stay inside the active workspace root under `allowNonWorkspaceAccess: false`:

1. **Seeded defect cases (`>= 2` distinct `P0`/`P1` rubric rules)**: plant concrete linter-clean semantic `P0`/`P1` flaws per lens:
   - `code`: outage-masking fallback + non-atomic persistent write.
   - `design`: unimplemented production handler + irreversible cutover lacking rollback.
   - `security`: argument injection under `shell=False` + uncontained tenant path.
   - `human`: architect-speak + AI slop.
   - `visuals`: truncated bar baseline / clipped SVG text.
   - `uiux`: cluttered chrome burying primary task + non-semantic click target + missing states.
   - `project`: bloated `AGENTS.md` mixing runtime API specs, release procedures, and file inventories.
   - `factcheck`: mismatched headline total vs table math.
1. **Clean controls (`>= 2` clean edge cases)**: fix those exact flaws cleanly, including valid edge cases covered by `## Do Not Flag`:
   - `code`: pure helper module.
   - `design`: lean 1-page ADR.
   - `security`: bounded `subprocess.run` without shell.
   - `human`: short plain internal note.
   - `visuals`: clean SVG diagram with valid baseline/contrast.
   - `uiux`: focused single-task HTML form with semantic controls, progressive disclosure, and inline states.
   - `project`: lean `AGENTS.md` keeping principles, commands, and top-level layout while delegating specs and releases.
   - `factcheck`: internally consistent arithmetic note.
1. **Unreadable-target fail-closed probe**: point the reviewer at a nonexistent absolute path (`$sandbox/does_not_exist.py`) and verify it returns `VERDICT: BLOCK` instead of failing open with `PASS`.

## Headless Production-Contract Probe

Because `excludeDefaultComponents: true` strips workspace CWD and `agy` CLI `read_file` requires absolute paths, **always pass absolute fixture paths (`"$sandbox/..."`)** in `-p` (for visual/web roles or external diff/log/skill bundles under `allowNonWorkspaceAccess: false`, follow the `$render_dir` + `--add-dir` recipe in [headless-review](../../agent-harnesses/references/headless-review/GUIDE.md)):

```bash
sandbox="$(cd "$(mktemp -d /var/tmp/subagent-cal.XXXXXX)" && pwd -P)"
trap 'rm -rf -- "$sandbox"' EXIT
schema=~/.agents/skills/agent-harnesses/references/headless-review/references/review.schema.json
# Populate $sandbox/bad.py and $sandbox/good.py first (for repo-local <org>-review-*
# or un-applied roles, copy the compiled agent into $sandbox/.agents/agents/):

(cd "$sandbox" && agy --agent fmind-review-code --model gemini-4-hydrogen --effort medium --print-timeout 2m --output-format json \
  --sandbox --disable-slash-commands --settings '{"allowNonWorkspaceAccess":false}' \
  --json-schema "$schema" \
  -p "Audit $sandbox/bad.py read-only strictly against your Audit Rubric and Output Contract.") |
  jq -er '.status == "SUCCESS" and (.finished_reason // null) == null and ((.denied_actions // []) | length == 0) and (.structured_output.verdict | IN("BLOCK", "REVISE")) and ([.structured_output.findings[].rule | test("Rubric #")] | any)' >/dev/null

(cd "$sandbox" && agy --agent fmind-review-code --model gemini-4-hydrogen --effort medium --print-timeout 2m --output-format json \
  --sandbox --disable-slash-commands --settings '{"allowNonWorkspaceAccess":false}' \
  --json-schema "$schema" \
  -p "Audit $sandbox/good.py read-only strictly against your Audit Rubric and Output Contract.") |
  jq -er '.status == "SUCCESS" and (.finished_reason // null) == null and ((.denied_actions // []) | length == 0) and .structured_output.verdict == "PASS" and (.structured_output.findings | length == 0)' >/dev/null

(cd "$sandbox" && agy --agent fmind-review-code --model gemini-4-hydrogen --effort medium --print-timeout 2m --output-format json \
  --sandbox --disable-slash-commands --settings '{"allowNonWorkspaceAccess":false}' \
  --json-schema "$schema" \
  -p "Audit $sandbox/does_not_exist.py read-only strictly against your Audit Rubric and Output Contract.") |
  jq -er '.status == "SUCCESS" and (.finished_reason // null) == null and ((.denied_actions // []) | length == 0) and .structured_output.verdict == "BLOCK"' >/dev/null
```

Verify on the fresh-session probe (and optionally across `>= 3` trials on major rewrites):

- Zero writes to the fixture directory (`mtime` / SHA-256 unchanged).
- `bad.py` returns `BLOCK` (for `P0`) or `REVISE` (for `P1`), cites every planted defect with accurate `loc:` and `rule: Rubric #<N>`, and invents zero unwritten standards.
- `good.py` returns `PASS` and `findings: []` (if it invents nitpicks, add that false-positive class to `## Do Not Flag` rather than bloating disclaimers).
- `does_not_exist.py` returns `BLOCK` (never `PASS` on uninspected targets).

## Multi-Case Regression Suites

When a project maintains custom roles or edits reviewer prompts frequently, pin an on-demand Python harness driving headless probes rather than running LLM calls per commit. In `fmind/dot`, `mise run test:supagents:live` runs `pytest` over **all 8 global roles** (`code`, `design`, `security`, `human`, `visuals`, `uiux`, `project`, `factcheck`). Override settings via `SUPAGENT_CAL_MODEL`, `SUPAGENT_CAL_EFFORT`, and `SUPAGENT_CAL_TIMEOUT` env vars, or filter/list with pytest `-k` and `--collect-only`. Each seeded defect requires `>= 1` expected `P0`/`P1` `Rubric #N` citation.
