---
name: statusline
description: "Configure or diagnose the managed agy status line and terminal title."
---

# Status Line and Title

Managed CLI settings invoke `~/.gemini/antigravity-cli/display.py` (`exec python3 -I -S`, Python 3.9+, stdin JSON only, control-char stripped, zero network/disk I/O) with `statusline` or `title`:

- **`statusline`**:
  - Renders ANSI + GoogleSansCode Nerd Font Mono segments (`NO_COLOR` / `TERM=dumb` emits plain text), dropping lower-priority segments on narrow widths (`display.py` owns exact segments and glyphs, including `✖` on errors).
  - In `agy 1.5.30+`, `used_percentage` tracks usage toward the auto-compaction ceiling (`usageIndicators` and child-approval updates landed in `1.5.28+`).
- **`title`**: mirrors Claude Code (`✳` idle, `⚠` needs input, `◷` background, `◐` active + title or project). Neither mode prints accounts, IDs, full paths, or transcripts.
- **Toggles**: `/statusline off` (`delete`/`reset` reverts to built-in) and `/title off` disable until next apply. Set `stack_with_default: true` to stack below the built-in bar, and never set `statusLine`/`title` to a bare boolean (drops `command`).
- **Cadence & failures**: `agy` caps refresh at 300ms with a 5s timeout, auto-disables after 30 consecutive failures until `/statusline enable`, and owns OSC 7501 ([status line](https://antigravity.google/docs/cli/statusline/), [title](https://antigravity.google/docs/cli/title/)).
