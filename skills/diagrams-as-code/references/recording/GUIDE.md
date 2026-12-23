---
name: recording
description: "Record reproducible, isolated terminal demos with VHS and FFmpeg."
---

# Reproducible Terminal Recordings

Record executable terminal demos with VHS.

[diagrams-as-code](../../SKILL.md) owns branding, while the target project owns output paths and delivery.

## Workflow

### 1. Pretest on synthetic fixtures and preflight tools

- Run the demonstrated command in a disposable directory and verify its exit code, since VHS typing a command does not check success.
- Require VHS and FFmpeg, which render terminals natively via CVT without `ttyd` or headless Chromium on Linux and macOS.
- Verify the target binary and exact font before recording (`vhs validate` checks syntax only), and pass `-nostdin` to FFmpeg in non-interactive scripts.

```bash
# Pin in projects when adopting VHS:
# mise use --pin vhs ffmpeg
vhs --version
ffmpeg -version
fc-match -f '%{file}' 'GoogleSansCode Nerd Font Mono'
```

### 2. Adapt the tape and theme

- Adapt [demo.tape](templates/demo.tape) with dimensions, font, typing speed, and bounded waits (`Wait` on observable output under an outer process timeout).
- Copy the Fmind VHS theme or write a single `Set Theme {...}` line with customer ANSI colors from [fmind/theme](https://github.com/fmind/theme).

```bash
cp ~/.agents/themes/vhs/fmind.tape theme.tape
```

### 3. Supervise in a clean HOME

- Confirm the `fc-match` font family before accepting fallbacks, then run [record.py](scripts/record.py) through `mise exec` so resolved tool paths run without personal shell config or credentials.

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
- **Pre-resolve mise binaries**: Overriding `HOME` hides `~/.config/mise/config.toml` and breaks mise shims, so wrap `record.py` with `mise exec -- ...` or prepend real tool directories to `PATH`.
- **Never publish implicitly**: `vhs publish`, `--publish`, and `vhs serve` expose assets or ports and require separate authorization.

```bash
# Alternative when mise exec is unavailable:
PATH="$(dirname "$(mise which vhs)"):$(dirname "$(mise which ffmpeg)"):$PATH" python3 -I ~/.agents/skills/diagrams-as-code/references/recording/scripts/record.py <font-file> demo.tape
```

### Rendering and fonts

- **Keep the final frame readable without scroll-off**: Prefer compact flags like `--json`, `Set Margin 14`, and `Set MarginFill "#F1F3F4"` so every command remains visible on light and dark GitHub backgrounds.
- **Verify fonts explicitly**: Diagnose missing fonts with `fc-match`, and never accept an unintended fallback or partial render as success.

## Documentation

- [VHS commands and prerequisites](https://github.com/charmbracelet/vhs)
- [VHS releases](https://github.com/charmbracelet/vhs/releases)
- [FFmpeg](https://ffmpeg.org/documentation.html)
