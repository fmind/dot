---
name: full-review
description: "Review diffs, PRs, or repos for readiness: smoke tests, HTTP/DNS probes (xh/hurl/doggo), dead code, ignores."
---

# Full Review

Deliver a fixed, proven tree on whole-repo runs or a read-only report on diff, PR, or smoke runs.

Defer to repository-specific qualification skills (such as `dot-release`), covering only gaps.

## Scope & Mode

- **Scope**: Route diffs and PRs to [diff-review](references/diff-review.md), whole-repo sweeps to [repo-audit](references/repo-audit.md), and smoke or ignore checks to the guides below.
- **Mode**: Default whole-repo runs to `fix` and diff, PR, and smoke runs to `report` (never approve PRs, comment, or deploy).
- **Isolation**: Isolate formatters in a [worktree](../git-delivery/references/worktree.md) when unrelated edits exist.

## Workflow

### 1. Capture baseline and run gates

- Record `git status --short`, diffs, tag, and `git fetch`, leaving dirty work untouched.
- Read `AGENTS.md`, `README.md`, and local skills, then run repo gates (`mise run check` or `mise run all`), [smoke](references/smoke.md), and scanners.

### 2. Audit, review, and fix

- Run [repo-audit](references/repo-audit.md) on whole-repo runs and follow [subagent](../subagent/SKILL.md) (`Tier 1` to `Tier 3` based on scope and risk) with pre-captured diffs, file manifests, and present root docs.
- On deployable services, verify [Launch Readiness (Solo PRR)](../docs/references/runbook-postmortem.md#launch-readiness-solo-prr) covering SLOs, alerts, notification routing, cost ceilings, private IAM, probes, backups, and rollback.
- Fix verified `P0`-`P1` findings with tests per [balancing](../subagent/references/balancing.md), rerun gates, and run a fresh Round-2 reviewer on blocking fix diffs.

### 3. Report and ratchet

- Emit the verdict (`ready`, `ready with caveats`, or `blocked`), [proof ladder](#proof-ladder) rung, `path:line` evidence, decisions, and gaps.
- Ratchet recurring `P1` defects via [lesson-learned](../skillify/references/lesson-learned.md).

## Proof ladder

- Claim only the highest proven rung (`source-ready` -> `local-green` -> `exact-head-CI` -> `runtime-proven` -> `deployed` -> `release-published`) with artifact ID, environment, command, and timestamp.

## Task guides

<!-- guides:start -->

- [diff-review](references/diff-review.md): Review a diff, branch, or PR read-only: test strength, scope creep, and ranked findings.
- [http-probing](references/http-probing.md): Probe HTTP with xh, run hurl smoke checks, query DNS with doggo.
- [repo-audit](references/repo-audit.md): Whole-repo audit dimensions for dead code, clones, sizing, and security.
- [smoke](references/smoke.md): Smoke-test every repo task and CLI command, treating warnings as failures.
- [update-ignores](references/update-ignores.md): Audit and fix .gitignore, .ignore, .dockerignore, and tool excludes for the stack.

<!-- guides:end -->

## Documentation

- [Google Code Review](https://google.github.io/eng-practices/review/)
- [pull-request](../github/references/pull-request.md)
- [cloud-run](../gcloud/references/cloud-run/GUIDE.md)
- [continuation](../agent-harnesses/references/task-prompts/references/continuation.md)
