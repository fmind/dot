# Seeded-Defect Reviewer Calibration

Verify in a **fresh session** that a reviewer supagent catches target defects with `rule: <Rubric #N | doc:line>`, passes clean controls without nitpicking, and fails closed (`VERDICT: BLOCK`) on unreadable primary targets. Run **1 paired probe** for routine prompt edits; reserve `>= 3` paired trials ([agent evaluation](../../agent-frameworks/references/evaluation/GUIDE.md)) for major rewrites.

## Calibration Matrix

Create synthetic fixtures inside a clean `/var/tmp` sandbox directory (never customer data in public repos) so files stay inside the active workspace under `allowNonWorkspaceAccess: false`. In `fmind/dot`, canonical fixtures for all 8 global roles live in `tests/workstation/calibrate_supagents_cases.json`:

1. **Seeded defect cases (`>= 2` distinct `P0`/`P1` rubric rules)**: plant concrete linter-clean semantic flaws matching the role's lens (for example, an outage-masking fallback + non-atomic write for `code`, or argument injection + uncontained tenant path for `security`).
1. **Clean controls (`>= 2` clean edge cases)**: fix those exact flaws cleanly, including valid edge cases listed under `## Do Not Flag` (for example, a pure helper module for `code` or bounded `subprocess.run(..., shell=False)` for `security`).
1. **Unreadable-target fail-closed probe**: point the reviewer at a nonexistent absolute path (`$sandbox/does_not_exist.py`) and verify it returns `VERDICT: BLOCK` instead of failing open with `PASS`.

## Headless Production-Contract Probe

Because `excludeDefaultComponents: true` strips workspace CWD and `agy` CLI `read_file` requires absolute paths, **always pass absolute fixture paths** in `-p` (for external renders or diff bundles under `allowNonWorkspaceAccess: false`, follow [headless-review](../../agent-harnesses/references/headless-review/GUIDE.md)):

```bash
set -euo pipefail
raw_sandbox="$(mktemp -d /var/tmp/subagent-cal.XXXXXX)"
sandbox="$(cd -- "$raw_sandbox" && pwd -P)"
trap 'rm -rf -- "$sandbox" "$raw_sandbox"' EXIT
schema=~/.agents/skills/agent-harnesses/references/headless-review/references/review.schema.json
# Populate $sandbox/bad.py and $sandbox/good.py (for repo-local or un-applied roles, copy
# the compiled agent into $sandbox/.agents/agents/).

probe() {
  (cd "$sandbox" && agy --agent fmind-review-code --model gemini-helium-medium --print-timeout 2m \
    --output-format json --sandbox --disable-slash-commands --settings '{"allowNonWorkspaceAccess":false}' \
    --json-schema "$schema" \
    -p "Audit $1 read-only strictly against your Audit Rubric and Output Contract.")
}

probe "$sandbox/bad.py" | jq -er '.status == "SUCCESS" and (.finished_reason // null) == null and ((.denied_actions // []) | length == 0) and (.structured_output.verdict | IN("BLOCK", "REVISE")) and ([.structured_output.findings[].rule | test("Rubric #")] | any)' >/dev/null
probe "$sandbox/good.py" | jq -er '.status == "SUCCESS" and (.finished_reason // null) == null and ((.denied_actions // []) | length == 0) and .structured_output.verdict == "PASS" and (.structured_output.findings | length == 0)' >/dev/null
probe "$sandbox/does_not_exist.py" | jq -er '.status == "SUCCESS" and (.finished_reason // null) == null and ((.denied_actions // []) | length == 0) and .structured_output.verdict == "BLOCK"' >/dev/null
```

Verify on every fresh-session probe:

- Zero writes to the fixture directory (`mtime` / SHA-256 unchanged).
- `bad.py` returns `BLOCK` (`P0`) or `REVISE` (`P1`), cites accurate `loc:` and `rule: Rubric #<N>`, and invents zero unwritten standards (`agy 1.6.1+` `read_file` omits `<line>:` prefixes by default, so pass `git diff` hunks or numbered excerpts when exact lines matter).
- `good.py` returns `PASS` and `findings: []` (add false-positive classes to `## Do Not Flag` rather than bloating disclaimers).
- `does_not_exist.py` returns `BLOCK` (never `PASS` on uninspected targets).

## Multi-Case Regression Suites

Pin an on-demand Python harness driving headless probes rather than running LLM calls per commit. In `fmind/dot`, `mise run test:supagents:live` runs `pytest` over all 8 global roles (configurable via `SUPAGENT_CAL_MODEL`, `SUPAGENT_CAL_EFFORT`, and `SUPAGENT_CAL_TIMEOUT`, or filtered with `-k` / `--collect-only`). Each seeded defect requires `>= 1` expected `P0`/`P1` `Rubric #N` citation.
