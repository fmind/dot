---
name: full-review
description: "Review diffs, PRs, or repos for readiness: smoke tests, HTTP/DNS probes (xh/hurl/doggo), dead code, ignores."
license: MIT
metadata:
  kind: task
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/full-review
  created: "2026-10-04"
  updated: "2026-12-06"
---

# Full Review

Deliver a fixed, proven tree on whole-repo runs or a read-only report on diff/PR/smoke runs. Defer to repo qualification skills (e.g., `dot-release`), covering only gaps.

## Scope & Mode

- **Scope**: diffs/PRs → [diff-review](references/diff-review.md), smoke → [smoke](references/smoke.md), ignores → [update-ignores](references/update-ignores/GUIDE.md), and whole-repo → [repo-audit](references/repo-audit.md) (`deep` checks all tracked files, while `upkeep` skips inventory).
- **Mode**: whole-repo defaults to `fix`, while diff/PR/smoke default to `report`. Isolate formatters in a [worktree](../git-delivery/references/git-worktree/GUIDE.md), and never approve PRs, comment, or deploy.

## Workflow

1. **Baseline & gates**: inspect `git status --short`, diffs, tag, and `git fetch` (keep dirty work). Read `AGENTS.md`/`README.md`/skills, then run repo gates (e.g., `mise run check` / `all`), tests, [smoke](references/smoke.md), and scanners.
1. **Audit & review**: run [repo-audit](references/repo-audit.md) on whole-repo runs, pre-capture a `git diff` or bounded file manifest for `read_file`-only reviewers, then run the [subagent](../subagent/SKILL.md) critic loop (name skips).
1. **Fix & prove**: fix verified `P0`–`P1`s + tests balanced per [balancing](../subagent/references/balancing.md) (take quick `P2`/`DELETIONS` once, and hold architectural forks), then rerun repo gates and a fresh Round-2 reviewer only on the fix diff for blocking `P0`–`P1` fixes ([subagent](../subagent/SKILL.md)).
1. **Report & ratchet**: emit verdict (`ready` | `ready with caveats` | `blocked`), [proof ladder](#proof-ladder) rung, `path:line` evidence, a 1-line override in the closing caveat line of `## Explain` (or `## Decisions`) for any downgraded or deferred `P1` (and a compact `Trade-Offs` table only when `>= 2` reviewers collide), decisions, and gaps. Ratchet recurring `P1`s (`>= 2`) via [lesson-learned](../skillify/references/lesson-learned.md).

## Supagent Routing

Follow [subagent](../subagent/SKILL.md#triggering--coordinator-loop) (pass active `SKILL.md` paths plus pre-generated diffs or bounded file manifests): start with `1` primary role on diffs, cap whole-repo sweeps at `2` roles by default (`fmind-review-code` + `fmind-review-security`), and add `fmind-review-design` only for architectural or multi-module changes (or `fmind-review-factcheck` for external claims, isolated on secret-bearing repos per [cross-harness-agents](../agent-harnesses/references/cross-harness-agents.md#permission-limits)). Switch follow-up reviews of the same repo to diff-only (`git diff <base>`) instead of repeating full-repo sweeps back-to-back.

## Proof ladder

Claim only the highest proven rung (`source-ready` → `local-green` → `exact-head-CI` → `runtime-proven` → `deployed` → `release-published`) with artifact ID, env, command, and timestamp.

## Severity

- Use the canonical **`P0` / `P1` / `P2`** severity scale and arbitration rules in [balancing](../subagent/references/balancing.md) (omit nits, with no `P3` tier).
- Cite `path:line`, trigger, evidence, impact, and minimal fix (or `"none material"`).

## Task guides

<!-- guides:start -->

- [diff-review](references/diff-review.md): Review a diff, branch, or PR read-only: test strength, scope creep, and ranked findings.
- [http-probing](references/http-probing.md): Probe HTTP with xh, run hurl smoke checks, query DNS with doggo.
- [smoke](references/smoke.md): Smoke-test every repo task and CLI command. Warnings count as failures.
- [update-ignores](references/update-ignores/GUIDE.md): Audit and fix .gitignore, .ignore, .dockerignore, and tool excludes for the stack.

<!-- guides:end -->

## Documentation

- [Google Code Review](https://google.github.io/eng-practices/review/) · [Vulture](https://github.com/jendrikseipp/vulture) · [ast-grep](https://ast-grep.github.io/) · [pull-request](../github/references/pull-request.md) · [issues](../github/references/issues/GUIDE.md) · [cloud-run](../gcloud/references/cloud-run/GUIDE.md) · [continuation](../agent-harnesses/references/task-prompts/references/continuation.md).
