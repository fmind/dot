---
name: recording
description: "Record reproducible, isolated terminal demos with VHS (2.0+) and FFmpeg."
---

# Reproducible Terminal Recordings

Record executable terminal demos with VHS.

[diagrams-as-code](../../SKILL.md) owns branding, while the target project owns output paths and delivery.

## Workflow

### 1. Pretest on synthetic fixtures and preflight tools

- Run the demonstrated command in a disposable directory and verify its exit code, since VHS typing a command does not check success.
- Verify `vhs --version` (`2.0.0+` and `ffmpeg` render terminals natively via CVT with zero `ttyd` or headless Chromium dependency on Linux and macOS; pin `mise use --pin vhs ffmpeg` in projects).
- Verify `ffmpeg -version` (pass `-nostdin` in non-interactive scripts), the target binary, and the exact font (`vhs validate` checks syntax only).

### 2. Adapt the tape and theme

- Adapt [demo.tape](templates/demo.tape) with dimensions, font, typing speed, and bounded waits (`Wait` on observable output under an outer process timeout).
- Copy the Fmind VHS theme or write a single `Set Theme {...}` line with customer ANSI colors ([fmind/theme](https://github.com/fmind/theme)).

```bash
cp ~/.agents/themes/vhs/fmind.tape theme.tape
```

### 3. Supervise in a clean HOME

- Locate the reviewed font (`fc-match -f '%{file}' 'GoogleSansCode Nerd Font Mono'` on Linux, verifying the family before accepting fallbacks) and run [record.py](scripts/record.py) through `mise exec` so resolved tool paths run without personal shell config or credentials.

```bash
mise exec -- python3 -I ~/.agents/skills/diagrams-as-code/references/recording/scripts/record.py <font-file> demo.tape
```

### 4. Inspect frames and retain sources

- Check opening, output, and final frames for legibility, clipping, font fallback, leaks, and pacing.
- Keep a short `Sleep` after `Screenshot` (captured on the next frame) and confirm the PNG exists.
- Commit `.tape`, `theme.tape`, synthetic fixtures, and static or text fallbacks alongside exports, recording tool and theme versions.

## Gotchas

### Execution and isolation

- **Tapes execute code**: Audit `Type`, `Source`, `Env`, and `Output` in external tapes (`Hide` suppresses frames, not side effects).
- **Scrub inherited env**: Pass an explicit `env` dict so `BASH_ENV`, prompt hooks, and secrets stay out.
- **Pre-resolve mise binaries**: Because overriding `HOME` hides `~/.config/mise/config.toml` and breaks mise shims like `vhs` and `ffmpeg`, pre-resolve real tool directories into `PATH` via `mise exec -- ...` or `PATH="$(dirname "$(which vhs)"):$(dirname "$(which ffmpeg)"):$PATH"` before calling `record.py`.
- **Never publish implicitly**: `vhs publish`, `--publish`, and `vhs serve` expose assets or ports and require separate authorization.

### Rendering and fonts

- **Keep the final frame readable without scroll-off**: Prefer compact flags like `--json`, `Set Margin 14`, and `Set MarginFill "#F1F3F4"` (matching light themes on both light and dark GitHub backgrounds) so every command remains visible at the end of the GIF.
- **Verify fonts explicitly**: Diagnose missing fonts via `fc-match`, and never accept an unintended fallback or partial render as success.

## Documentation

- [VHS commands and prerequisites](https://github.com/charmbracelet/vhs)
- [VHS releases](https://github.com/charmbracelet/vhs/releases)
- [FFmpeg](https://ffmpeg.org/documentation.html)
