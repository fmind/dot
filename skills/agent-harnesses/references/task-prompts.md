---
name: task-prompts
description: "Write task, delegation, and handoff prompts, or resume and fork sessions."
---

# Task and Continuation Prompts

Write self-contained prompts for agents without this conversation, or resume native sessions first ([conversations](https://antigravity.google/docs/cli/conversations/)).

[agent-frameworks](../../agent-frameworks/SKILL.md) owns embedded application prompts.

## Task Prompts

### 1. Lock scope and capture live state

- Pick fresh task, spec contract, or continuation (including multi-session `/teamwork` or wave resumes).
- Inspect `git status --short --branch`, completed proof, stopping point, failed approaches, and rationales before writing.

### 2. Draft non-empty sections

- Cover objective, authority, constraints and rejected approaches, verified facts, current state, next step, verification, and return format.
- For non-trivial features or autonomous runs, add a Spec Contract per [spec](../../docs/references/spec.md) with `Out of Scope`, testable invariants, and [proof rung](../../engineering/references/craft.md#proof-ladder).
- For high-stakes `/goal` runs, link [Go testing](../../go/references/testing.md) or [Python testing](../../python/references/testing.md) acceptance claims.

### 3. Save, ignore, and audit tests

- Write `.agents/prompts/<YYYY-MM-DD>-<slug>.md` (or `~/.agents/prompts/` outside Git).
- For wave runs, maintain `.agents/prompts/TODO.md` and archive finished wave prompts in `.agents/prompts/archive/`.
- Keep `.agents/prompts/` untracked via global Git ignore (append to `.git/info/exclude` if `git check-ignore -q` exits `1`).
- Authority travels with the task, cite `path:line` rather than pasting `AGENTS.md`, and audit test diffs (`git diff -- tests/ ':(glob)**/*_test.go'`) on autonomous runs.

## Continuation

Prefer native resume, compact, or fork (`agy -c`, `agy -r <id>`, `/compact`, `/fork` paired with [worktree](../../git-delivery/references/worktree.md)) over manual handoffs when history carries over.

Re-check `git status --short --branch` and `.agents/prompts/TODO.md` before starting a wave slice, and prune old threads via [antigravity](antigravity.md#shared-server-remote-control--maintenance).

### Handoff before `/clear`

- Record `git status --short --branch`, `git rev-parse --short HEAD`, staged vs unstaged paths, worktrees, and live `/tasks` or PIDs without stopping them.
- Draft the sections above omitting narration, passing logs, `AGENTS.md` rules, secrets, and private text, then append verbatim:

```markdown
## Resume

Read this whole file. Compare `git status --short --branch` and `git rev-parse --short HEAD` with the recorded state and report any drift before acting. Reuse recorded proof only while its inputs are unchanged, start at the next step, and keep the recorded authority boundaries. Delete this file once the work lands; it is task-owned scratch.
```

- Save `<YYYY-MM-DD>-handoff-<slug>.md` (suffix, never overwrite), copy via `wl-copy < "$handoff"` (`pbcopy`/`xclip`), or copy a pointer line if over ~8,000 chars.
- Report saved path, copy form (full vs pointer), and conversation-bound background tasks that stop on `/clear`.
