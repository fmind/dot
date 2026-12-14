---
name: full-review
description: "Review diffs, PRs, or repos for readiness: smoke tests, HTTP/DNS probes (xh/hurl/doggo), dead code, ignores."
---

# Full Review

Deliver a fixed, proven tree on whole-repo runs or a read-only report on diff, PR, or smoke runs.

Defer to repository-specific qualification skills (such as `dot-release`), covering only gaps.

## Scope & Mode

- **Scope**: Route diffs and PRs to [diff-review](references/diff-review.md), smoke checks to [smoke](references/smoke.md), ignore audits to [update-ignores](references/update-ignores/GUIDE.md), and whole-repo sweeps to [repo-audit](references/repo-audit.md) (`deep` checks all tracked files while `upkeep` skips inventory).
- **Mode**: Default whole-repo runs to `fix` and diff, PR, and smoke runs to `report`.
- **Isolation and authority**: Isolate formatters in a [worktree](../git-delivery/references/git-worktree/GUIDE.md), and never approve PRs, comment, or deploy.

## Workflow

### 1. Capture baseline and run gates

- Record `git status --short`, diffs, current tag, and `git fetch` while keeping dirty work untouched.
- Read `AGENTS.md`, `README.md`, and local skills, then run repository gates (such as `mise run check` or `mise run all`), tests, [smoke](references/smoke.md), and scanners.

```bash
git status --short
git fetch origin
# run repo quality gates:
mise run check
```

### 2. Audit and run reviewer loop

- Run [repo-audit](references/repo-audit.md) on whole-repo runs.
- Pre-capture a `git diff` or bounded file manifest for `read_file`-only reviewers, then run the [subagent](../subagent/SKILL.md) critic loop and name any skipped checks.

### 3. Fix and prove

- Fix verified `P0`-`P1` findings with tests balanced per [balancing](../subagent/references/balancing.md), taking quick `P2` and `DELETIONS` once while holding architectural forks.
- Rerun repository gates and invoke a fresh Round-2 reviewer on the fix diff for blocking `P0`-`P1` fixes ([subagent](../subagent/SKILL.md)).

### 4. Report and ratchet

- Emit the verdict (`ready`, `ready with caveats`, or `blocked`), [proof ladder](#proof-ladder) rung, `path:line` evidence, decisions, and gaps.
- Note any downgraded `P1` in the closing caveat line (add a `Trade-Offs` table only when reviewers collide), and ratchet recurring `P1` defects via [lesson-learned](../skillify/references/lesson-learned.md).

## Supagent Routing

- Follow [subagent](../subagent/SKILL.md#triggering--coordinator-loop) with active `SKILL.md` paths plus pre-captured diffs or file manifests.
- Default to `1` role on diffs and `2` roles on whole-repo sweeps, switching follow-ups to diff-only.

## Proof ladder

- Claim only the highest proven rung (`source-ready` -> `local-green` -> `exact-head-CI` -> `runtime-proven` -> `deployed` -> `release-published`) with artifact ID, environment, command, and timestamp.

## Severity

- Use the canonical `P0` / `P1` / `P2` severity scale and arbitration rules in [balancing](../subagent/references/balancing.md), omitting nits with no `P3` tier.
- Cite `path:line`, trigger, evidence, impact, and minimal fix (or `"none material"`).

## Task guides

<!-- guides:start -->

- [diff-review](references/diff-review.md): Review a diff, branch, or PR read-only: test strength, scope creep, and ranked findings.
- [http-probing](references/http-probing.md): Probe HTTP with xh, run hurl smoke checks, query DNS with doggo.
- [smoke](references/smoke.md): Smoke-test every repo task and CLI command, treating warnings as failures.
- [update-ignores](references/update-ignores/GUIDE.md): Audit and fix .gitignore, .ignore, .dockerignore, and tool excludes for the stack.

<!-- guides:end -->

## Documentation

- [Google Code Review](https://google.github.io/eng-practices/review/)
- [Vulture](https://github.com/jendrikseipp/vulture)
- [ast-grep](https://ast-grep.github.io/)
- Companion skills: [pull-request](../github/references/pull-request.md), [issues](../github/references/issues/GUIDE.md), [cloud-run](../gcloud/references/cloud-run/GUIDE.md), [continuation](../agent-harnesses/references/task-prompts/references/continuation.md).
