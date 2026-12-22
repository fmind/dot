# Continuation

Prefer native host resume or compaction, and write a handoff only when conversation history will not carry over.

[agy-cli](../../agy-cli/GUIDE.md) owns other agy session features.

## Choose the path

### Resume and rewind

- **Resume from CLI**: Use `agy -c` for the latest conversation or `agy -r <id>` as an alias for `agy --conversation <id>`.
- **Resume in-session**: `/resume [id]` accepts any unique ID prefix, with `F2` to rename, `F4` to delete, and `Tab` then `Other` to import App threads.
- **Navigate and rewind**: Press `Esc` twice on an empty prompt for transcript mode (`/` search, `[` or `]` jump, and `r` for chat-only rewind without touching files).
- **Rename and prune**: `/rename` works before the first message, and old threads prune cleanly via the CLI below.

```bash
agy -c
agy -r <id>
# List and dry-run prune:
agy conversations list
agy conversations clean --dry-run --older-than <dur> --keep-recent <n>
```

### Compact, fork, and handoff

- **Compact long sessions**: `/compact [message]` summarizes context and answers `message`, while `/context` shows usage.
- **Re-anchor wave runs**: On multi-session `/teamwork` or wave resumes, inspect `git status --short --branch`, `.agents/prompts/TODO.md`, and active `/teamwork` artifacts before starting the next slice.
- **Fork cleanly**: `/fork [project_id]` clones history (canceling active `/goal` and linking large `scratch/` or artifact folders whose originals delete with the source thread), best paired with [git-worktree](../../../../git-delivery/references/git-worktree.md) for parallel edits.
- **Fresh start**: Save and copy a handoff below, run `/clear`, and paste the prompt or pointer line.

## Handoff workflow

### 1. Freeze state

- Record `git status --short --branch`, `git rev-parse --short HEAD`, staged vs unstaged paths, worktrees, and live `/tasks`, servers, or subagents with handles or PIDs without stopping anything.

### 2. Write the handoff

- Use the [parent sections](../GUIDE.md) covering objective and authority, quoted user corrections, rejected approaches, current state with proof, imperative next step, and `path:line` handles.
- Omit tool narration, passing logs, repo or `AGENTS.md` rules, secrets, and private text, then append this block verbatim:

```markdown
## Resume

Read this whole file. Compare `git status --short --branch` and `git rev-parse --short HEAD` with the recorded state and report any drift before acting. Reuse recorded proof only while its inputs are unchanged, start at the next step, and keep the recorded authority boundaries. Delete this file once the work lands; it is task-owned scratch.
```

### 3. Save

- Write `<YYYY-MM-DD>-handoff-<slug>.md` in the [parent inbox](../GUIDE.md), adding a suffix instead of overwriting.

### 4. Copy

- Copy with `pbcopy`, `wl-copy`, or `xclip -selection clipboard` without shell-quoting content.
- If requested or over ~8,000 chars, copy `Continue from <absolute path>: read it fully, verify the recorded state, then do the next step.` instead.

```bash
wl-copy < "$handoff"
```

### 5. Confirm

- Report the saved path, copied form (full vs pointer), and any background work that may need restarting after `/clear`.

## Gotchas

- **Authority never expands**: Record only existing approvals, exact staged selections, and whether conversation-bound background tasks stop on `/clear`.

## Documentation

- [Antigravity conversations](https://antigravity.google/docs/cli/conversations/)
- `agy --help`
