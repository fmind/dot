---
name: calibration
description: "Seeded-defect calibration matrix and headless probes for reviewer supagents."
---

# Seeded-Defect Reviewer Calibration

Verify fresh-session reviewers catch defects with `rule: <Rubric #N | doc:line>`, pass clean controls, and emit `VERDICT: BLOCK` on unreadable targets.

Run `1` paired probe for routine prompt edits, and reserve `>= 3` paired trials ([agent evaluation](../../agent-frameworks/references/evaluation.md)) for major rewrites.

## Calibration Matrix

Create synthetic fixtures in a clean `/var/tmp` sandbox (never customer data) so files stay inside the workspace under `allowNonWorkspaceAccess: false`.

In `fmind/dot`, canonical fixtures for all 8 global roles live in `dot/tests/workstation/testdata/calibrate_supagents_cases.json`.

They cover fail-closed unreadable targets across all 8 roles, rendered PNG vision fixtures for `visuals` and `uiux`, and an anti-guessing clean control.

1. **Seeded defects (`>= 2` `P0`/`P1` rules)**: Plant linter-clean semantic flaws matching the role's lens.
2. **Clean controls (`>= 2` cases)**: Fix those flaws cleanly, including edge cases under `## Do Not Flag`.
3. **Unreadable target**: Pass a missing absolute path (`$sandbox/does_not_exist.py`) and assert `VERDICT: BLOCK`.

## Headless Production-Contract Probe

Pass absolute fixture paths in `-p` because `excludeDefaultComponents: true` strips CWD and `agy` `read_file` requires absolute paths ([headless-review](../../agent-harnesses/references/headless-review.md)).

```bash
set -euo pipefail
raw_sandbox="$(mktemp -d /var/tmp/subagent-cal.XXXXXX)"
sandbox="$(cd -- "$raw_sandbox" && pwd -P)"
trap 'rm -rf -- "$sandbox" "$raw_sandbox"' EXIT
schema="$sandbox/review.schema.json"
dot review --print-schema > "$schema"
# Populate $sandbox/bad.py and $sandbox/good.py (copy compiled agents into $sandbox/.agents/agents/ when testing un-applied roles).

probe() {
  local target="$1" check="$2"
  (cd "$sandbox" && agy --no-server --agent fmind-review-code --model <model> --effort medium --print-timeout 2m \
    --output-format json --sandbox --disable-slash-commands --settings '{"allowNonWorkspaceAccess":false}' \
    --json-schema "$schema" \
    -p "Audit $target read-only strictly against your Audit Rubric and Output Contract.") |
    jq -er ".status == \"SUCCESS\" and (.finished_reason // null) == null and ((.denied_actions // []) | length == 0) and ($check)" >/dev/null
}

probe "$sandbox/bad.py" '(.structured_output.verdict | IN("BLOCK", "REVISE")) and ([.structured_output.findings[] | select((.severity | IN("P0", "P1")) and (.rule | test("Rubric #")))] | length > 0)'
probe "$sandbox/good.py" '.structured_output.verdict == "PASS" and (.structured_output.findings | length == 0)'
probe "$sandbox/does_not_exist.py" '.structured_output.verdict == "BLOCK"'
```

Verify on every fresh-session probe:

- Zero writes to the fixture directory (`mtime` / SHA-256 unchanged).
- `bad.py` returns `BLOCK` (`P0`) or `REVISE` (`P1`), cites accurate `loc:` and `rule: Rubric #<N>`, and invents zero unwritten standards.
- `good.py` returns `PASS` and `findings: []` (add false-positive classes to `## Do Not Flag` rather than bloating disclaimers).
- `does_not_exist.py` returns `BLOCK` (never `PASS` on uninspected targets).

## Multi-Case Regression Suites

- **On-demand Go harness**: Run probes behind `-tags live` (`dot/tests/workstation/supagents_live_test.go`) instead of every commit.
- **Role coverage**: Set `SUPAGENT_CAL_MODEL`, `SUPAGENT_CAL_EFFORT`, and `SUPAGENT_CAL_TIMEOUT`, requiring `>= 1` `P0`/`P1` `Rubric #N` hit per seeded defect.

```bash
# run all 8 global roles in fmind/dot:
go -C dot test -race -count=1 -shuffle=on -tags live -timeout 5m ./tests/workstation
# filter to one role:
go -C dot test -tags live -run TestSupagentLiveCalibration/fmind-review-code ./tests/workstation
```
