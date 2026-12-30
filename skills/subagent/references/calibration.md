---
name: calibration
description: "Seeded-defect calibration matrix and headless probes for reviewer supagents."
---

# Seeded-Defect Reviewer Calibration

Verify fresh-session reviewers catch defects with `rule: <Rubric #N | doc:line>`, pass clean controls, and emit `VERDICT: BLOCK` on unreadable targets.

Run `1` paired probe for routine prompt edits, and reserve `>= 3` paired trials ([agent evaluation](../../agent-frameworks/references/evaluation.md)) for major rewrites.

## Calibration Matrix

Create synthetic fixtures in a clean `/var/tmp` sandbox (never customer data) so files stay inside the workspace under `allowNonWorkspaceAccess: false`.

In `fmind/dot`, canonical fixtures live in `dot/tests/workstation/testdata/calibrate_supagents_cases.json`.

1. **Seeded defects (`>= 2` `P0`/`P1` rules)**: Plant linter-clean semantic flaws matching the role's lens.
2. **Clean controls (`>= 2` cases)**: Fix those flaws cleanly, including edge cases under `## Do Not Flag`.
3. **Unreadable target**: Pass a missing absolute path (`$sandbox/does_not_exist.py`) and assert `VERDICT: BLOCK`.

## Headless Production-Contract Probes

Pass absolute fixture paths in `-p` because clean-context reviewers strip CWD and `agy` `read_file` requires absolute paths ([headless-review](headless-review.md)).

For `fmind/dot`, run the canonical live calibration harness (owns sandbox isolation, schema checks, and per-role assertions):

```bash
go -C dot test -race -count=1 -shuffle=on -tags live -timeout 5m ./tests/workstation
```

For standalone repos, probe each fixture in a `/var/tmp` sandbox against [review.schema.json](review.schema.json) and verify on every run:

```bash
agy --no-server --agent <role> --model <model> --effort medium --print-timeout 2m \
  --output-format json --sandbox --disable-slash-commands \
  --settings '{"allowNonWorkspaceAccess":false}' --json-schema ~/.agents/skills/subagent/references/review.schema.json \
  -p "Audit $sandbox/bad.py read-only strictly against your Audit Rubric and Output Contract."
```

- Exit `0`, `status == "SUCCESS"`, absent `finished_reason`, empty `denied_actions`, and zero writes to the fixture directory (`mtime` / SHA-256 unchanged).
- `bad` fixture returns `BLOCK` (`P0`) or `REVISE` (`P1`), cites accurate `loc:` and `rule: Rubric #<N>`, and invents zero unwritten standards.
- `good` fixture returns `PASS` and `findings: []` (add false-positive classes to `## Do Not Flag` rather than bloating disclaimers).
- Missing target returns `BLOCK` (never `PASS` on uninspected targets).
