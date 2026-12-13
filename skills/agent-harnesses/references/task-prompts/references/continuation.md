# Continuation

Prefer native host resume or compaction, and write a handoff only when conversation history will not carry over. [agy-cli](../../agy-cli/GUIDE.md) owns other agy session features.

## Choose the path

- **Same agy session**:
  - _Resume (CLI)_: `agy -c` (latest, via `cache/last_conversations.json`) or `agy -r <id>` / `agy --resume <id>` (`agy 1.5.16+`, aliases for `agy --conversation <id>`).
  - _Resume (in-session)_: `/resume [id]` accepts any unique ID prefix from `agy conversations list` (`F2` renames, `F4` deletes, and `Tab` → `Other` imports App threads).
  - _Navigate & rewind_: press `Esc` twice on an empty prompt for transcript mode (`/` search, `[`/`]` jump, `r` for chat-only rewind without touching files; inline mode opens the rewind picker directly).
  - _Rename & prune_: `/rename` works before the first message (`1.5.19+`); prune old threads via `agy conversations list` and `agy conversations clean --dry-run [--older-than <dur>] [--keep-recent <n>]`.
- **Long agy session**: `/compact [message]` summarizes context and answers `message`, and `/context` shows usage.
- **Multi-session `/teamwork` or wave runs**: when asked to "continue" or "resume" tasks, re-anchor on live repo state first (`git status --short --branch`, `.agents/prompts/TODO.md`, and active `/teamwork` artifacts) before starting the next unfinished slice.
- **Branching**: `/fork [project_id]` clones conversation history (optionally into another project) and links large original `scratch/` or artifact folders without copying (this cancels active `/goal`, and deleting the original deletes those linked files). Pair it with [git-worktree](../../../../git-delivery/references/git-worktree/GUIDE.md) for parallel edits.
- **Fresh start**: save and copy a handoff below, run `/clear`, and paste the prompt or pointer line.

## Handoff workflow

1. **Freeze state**: record `git status --short --branch`, `git rev-parse --short HEAD`, staged vs unstaged paths, worktrees, and live `/tasks`, servers, or subagents with handles/PIDs (stop nothing).
1. **Write** using the [parent sections](../GUIDE.md):
   - Prioritize objective and authority, user corrections and rejected approaches (quoted when exact wording matters), current state with proof and imperative next step, failed approaches, and needed `path:line`/log/task handles.
   - Omit tool narration, passing logs, repo/`AGENTS.md` rules, secrets, and private text, and append verbatim:

   ```markdown
   ## Resume

   Read this whole file. Compare `git status --short --branch` and `git rev-parse --short HEAD` with the recorded state and report any drift before acting. Reuse recorded proof only while its inputs are unchanged, start at the next step, and keep the recorded authority boundaries. Delete this file once the work lands; it is task-owned scratch.
   ```

1. **Save** as `<YYYY-MM-DD>-handoff-<slug>.md` in the [parent inbox](../GUIDE.md), adding a suffix instead of overwriting.
1. **Copy** via [clipboard](../../../../clipboard/SKILL.md) without shell-quoting content. If requested or over ~8,000 chars, copy `Continue from <absolute path>: read it fully, verify the recorded state, then do the next step.` instead:

   ```bash
   python3 -I ~/.agents/skills/clipboard/scripts/copy.py < "$handoff"
   ```

1. **Confirm** saved path, copied form (full vs pointer), and any background work that may need restarting after `/clear`.

## Gotchas

- **Authority never expands**: record only existing approvals, exact staged selections, and whether conversation-bound background tasks stop on `/clear`.

## Documentation

- [Antigravity conversations](https://antigravity.google/docs/cli/conversations/) · `agy --help`
