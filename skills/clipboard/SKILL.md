---
name: clipboard
description: "Copy output, draft, snippet, or handoff prompt to clipboard (/clipboard: pbcopy/wl-copy/xclip)."
---

# Clipboard

`/clipboard` copies the latest requested deliverable verbatim to the system clipboard.

Optional arguments select a specific output or format.

## Workflow

### 1. Select the deliverable verbatim

- Copy the requested draft, prompt, command, snippet, table, or test output without assistant preambles, tool logs, or surrounding code fences unless Markdown was requested.
- Never regenerate or guess missing context, and ask if multiple outputs could match.

### 2. Pipe UTF-8 stdin to the helper

- Pipe the payload into [scripts/copy.py](scripts/copy.py) via `python3 -I` and a single-quoted heredoc, never shell interpolation or argv.
- Pipe from a `0600` scratch file (`< "$file"`) if the payload contains `CLIPBOARD_PAYLOAD` or exceeds 1 MiB (larger payloads belong in a file).
- Pass `--keep-final-newline` to preserve a trailing newline, or `--osc52` to force terminal OSC 52 on a TTY or Zellij PTY.

```bash
python3 -I ~/.agents/skills/clipboard/scripts/copy.py <<'CLIPBOARD_PAYLOAD'
The selected deliverable goes here, unchanged.
CLIPBOARD_PAYLOAD
```

### 3. Confirm without repeating the payload

- Rely on `copy.py` to verify copied bytes on macOS (`pbcopy`) and Linux (`wl-copy` or `xclip`, 5s timeout).
- On SSH, headless Linux, or Android AVF, `copy.py` falls back to unverified OSC 52 (max 74,994 bytes) only on a real TTY or Zellij PTY.
- On failure, report the native diagnostic directly without retrying or claiming success.

## Boundaries

- **Install backends only with consent**: Use `xclip` or `wl-clipboard` matching the session, and never use `sudo`.
- **No OSC 52 in captured tool output**: Never emit OSC 52 to captured stdout, since `copy.py` emits it only on an interactive TTY or a non-focus-stealing Zellij PTY.
- **Copy does not authorize paste**: Replacing the clipboard never authorizes pasting or sending the content elsewhere.

## Documentation

- [xclip](https://github.com/astrand/xclip)
- [xclip releases](https://github.com/astrand/xclip/releases)
- [wl-clipboard](https://github.com/bugaevc/wl-clipboard)
- [wl-clipboard releases](https://github.com/bugaevc/wl-clipboard/releases)
- Companion skills: [task-prompts](../agent-harnesses/references/task-prompts/GUIDE.md), [write/mail](../write/references/mail/GUIDE.md).
