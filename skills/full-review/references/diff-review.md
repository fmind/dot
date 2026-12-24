---
name: diff-review
description: "Review a diff, branch, or PR read-only: test strength, scope creep, and ranked findings."
---

# Diff Review

Review a diff, patch, branch, PR, or self-review in [full-review](../SKILL.md) `report` mode (read-only, no repo inventory or remote actions unless asked), ranking findings by [severity](../../subagent/references/balancing.md) against the exact base and head.

## Workflow

### 1. Resolve base and head

- Record the dirty tree, local commit, or PR head, and read full patches per changed path including generator inputs and locks.
- On large (250+ LOC) or core-logic diffs, inspect `git diff <base> -- claims/` and `claims/CONTEXT.md` first when present.
- Before reading raw hunks on those diffs, draft a brief 4-point walkthrough covering reading order for 3 to 5 key files, state and data-flow delta, assumed invariants, and top two silent failure modes.
- Pin `difftastic` per project (`mise use --pin difftastic`) when helpful to separate AST-neutral refactors from semantic edits.

```bash
# optional AST-aware diff:
git -c diff.external=difft diff
```

### 2. Test the tests and classify scope

- Run `dot check diff --base <base>` and audit `git diff <base> -- tests/` to confirm frozen assertions stayed intact, claim docstrings match assertions, and assertions fail without the fix.
- Optionally run a scoped scratch mutation probe on security, money, or data-loss boundaries per [mutation tests](../../python/references/testing/GUIDE.md#mutation-tests).
- Tag changed dependencies, gates, tool configs, public APIs, artifacts, and suspect hunks as **keep**, **split**, or **justify** without reverting or restaging hunks automatically.
- Flag any weakened gate or broadened ignore.

### 3. Audit sensitive paths and verify

- Route authz, upload, deserialization, subprocess, credential, and agent-tool diffs through [code-review](../../code-security/references/code-review/GUIDE.md).
- Run affected builds, unit and integration tests, static checks, and visual or browser renders (reusing passing checks only when inputs are unchanged, or running `mise run all` on cross-cutting changes).
- Fan out the best-suited read-only `fmind-review-*` specialists ([subagent](../../subagent/SKILL.md#triggering--coordinator-loop)), and isolate write-formatters on dirty trees ([dirty-tree rule](../../mise/SKILL.md#gotchas)).

## Documentation

- [agent-skills code-review-and-quality](https://github.com/addyosmani/agent-skills/blob/1401c8b8030e023baeebb31781a6653fe8e93026/skills/code-review-and-quality/SKILL.md)
- [gstack review](https://github.com/garrytan/gstack/blob/960c3a8d6c4d14cb4c5e551a8847f8ec7c4267df/review/SKILL.md)
