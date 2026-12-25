---
name: task-prompts
description: "Write task, delegation, and handoff prompts, or resume, compact, and fork agy sessions."
---

# Task and Continuation Prompts

Write self-contained prompts for an agent starting without this conversation.

[agent-frameworks](../../../agent-frameworks/SKILL.md) owns embedded application prompts, and [continuation](references/continuation.md) owns native session resume or compaction when state carries over.

## Workflow

### 1. Choose the mode and lock scope

- Pick a fresh task, spec contract, or continuation (including multi-session `/teamwork` or wave resumes).
- Lock down the objective, latest corrections, scope boundaries, and acceptance criteria.

### 2. Capture live state

- Inspect working tree status, branch, completed proof, exact stopping point, remaining work, failed approaches, and key decision rationales.
- Before `/clear`, follow [continuation](references/continuation.md) to save and copy the handoff prompt.

```bash
git status --short --branch
```

### 3. Draft non-empty sections

- Include objective, authority, constraints and rejected approaches, verified facts, current state, next step, verification, and return format.
- For non-trivial features or autonomous runs, add a lightweight Spec Contract per [spec-prd](../../../docs/references/spec-prd.md) with explicit `Out of Scope` items, testable invariants, target [verification tier](../../../python/references/testing/references/property-tests.md#verification-ladder) (`1`-`2`), and target [proof rung](../../../engineering/references/testing.md#proof-ladder).
- Route informal feedback bound for executable `tests/claims/` or Go claims through [spec](../../../docs/references/spec/GUIDE.md).
- For high-stakes or unattended runs like `/goal`, link [Python acceptance specs](../../../python/references/testing/references/acceptance.md) or [Go acceptance specs](../../../go/references/testing/references/acceptance.md) (or opt-in holdout checks outside the workspace).

### 4. Save and verify

- Write `.agents/prompts/<YYYY-MM-DD>-<slug>.md` under `git rev-parse --show-toplevel` (or `~/.agents/prompts/` outside Git), confirm zero hidden-context assumptions, and report the saved path.
- For multi-wave or parallel initiatives, maintain `.agents/prompts/TODO.md` with locked decisions, file-ownership matrix, and wave links, moving finished wave prompts into `.agents/prompts/archive/`.

## References

- [continuation](references/continuation.md): Resume, compact, or fork agy sessions, or copy a handoff before `/clear`.

## Gotchas

### Scope and provenance

- **Authority travels with the task**: Separate approved actions from proposals, since writing a prompt grants no new permission.
- **Cite, never paste**: Keep failures and proof gaps explicit, and reference `path:line` instead of copying source code or `AGENTS.md`.

### Hygiene and test audits

- **Keep `.agents/prompts/` untracked**: Global Git ignore covers `.agents/prompts/`, and if `git check-ignore` exits `1` on an external host, append it to `.git/info/exclude` instead of tracked `.gitignore`.
- **Audit test diffs on autonomous runs**: Inspect `git diff -- tests/ ':(glob)**/*_test.go'` for weakened assertions, added skips, or hardcoded fixtures before accepting a green exit.

```bash
git check-ignore -q .agents/prompts/x.md
```

## Documentation

- [Antigravity conversations](https://antigravity.google/docs/cli/conversations/)
- [AGENTS.md](https://agents.md)
- [spec](../../../docs/references/spec/GUIDE.md)
- [worktree](../../../git-delivery/references/worktree.md)
