---
name: clipboard
description: "Copy last output, draft, snippet, or handoff prompt to system clipboard (/clipboard) via pbcopy/wl-copy/xclip."
license: MIT
metadata:
  kind: task
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/clipboard
  created: "2026-10-03"
  updated: "2026-11-28"
---

# Clipboard

`/clipboard` copies the latest requested deliverable; optional arguments select a specific output or format.

## Workflow

1. **Select the deliverable verbatim**: draft, prompt, command, snippet, table, or test output—without assistant preambles, tool logs, or surrounding code fences (unless Markdown was requested). Never regenerate or guess missing context; ask if multiple outputs fit.
1. **Pipe UTF-8 stdin to [scripts/copy.py](scripts/copy.py)** via `python3 -I` and structured stdin or a single-quoted heredoc (never shell interpolation or argv). Pipe from a `0600` scratch file (`< "$file"`) if the payload contains `CLIPBOARD_PAYLOAD` or exceeds 1 MiB (which belongs in a file anyway); pass `--keep-final-newline` when a trailing newline is part of the deliverable:

   ```bash
   python3 -I ~/.agents/skills/clipboard/scripts/copy.py <<'CLIPBOARD_PAYLOAD'
   The selected deliverable goes here, unchanged.
   CLIPBOARD_PAYLOAD
   ```

1. **Confirm without repeating the payload**: `copy.py` verifies the clipboard byte-for-byte across macOS (`pbcopy`) and Linux (`wl-copy`/`xclip`, 5s timeout), falling back to OSC 52 (unverified, max 74,994 bytes) on SSH/headless Linux or Android AVF only when a real TTY or Zellij PTY is present. On failure, report the native diagnostic without retrying or claiming success.

## Boundaries

- **Install backends only with consent**: `xclip` or `wl-clipboard` matching the session; never `sudo`.
- **No OSC 52 in captured tool output**: never emit OSC 52 to captured stdout; `copy.py` only emits it on an interactive TTY or a non-focus-stealing Zellij PTY.
- **Copy ≠ paste**: replacing the clipboard never authorizes pasting or sending elsewhere.

## Documentation

- [xclip](https://github.com/astrand/xclip) · [wl-clipboard](https://github.com/bugaevc/wl-clipboard) · Releases: [xclip](https://github.com/astrand/xclip/releases), [wl-clipboard](https://github.com/bugaevc/wl-clipboard/releases)
- Companions: [task-prompts](../agent-harnesses/references/task-prompts/GUIDE.md), [write/mail](../write/references/mail/GUIDE.md).
