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
- Verify `vhs --version` (`2.0.0+` and `ffmpeg` are global in `fmind/dot`; VHS renders terminals natively via CVT with zero `ttyd` or headless Chromium dependency on Linux and macOS; pin `mise use --pin vhs ffmpeg` in projects).
- Verify `ffmpeg -version` (pass `-nostdin` in non-interactive scripts), the target binary, and the exact font (`vhs validate` checks syntax only).

### 2. Adapt the tape and theme

- Adapt [demo.tape](templates/demo.tape) with dimensions, font, typing speed, and bounded waits (`Wait` on observable output under an outer process timeout).
- Copy the Fmind VHS theme or write a single `Set Theme {...}` line with customer ANSI colors ([fmind/theme](https://github.com/fmind/theme)).

```bash
cp ~/.agents/themes/vhs/fmind.tape theme.tape
```

### 3. Supervise in a clean HOME

- Locate the reviewed font (`fc-match -f '%{file}' 'GoogleSansCode Nerd Font Mono'` on Linux, verifying the family before accepting fallbacks), save `record.py`, and run `mise exec -- python3 record.py <font-file>` so resolved tool paths run without personal shell config or credentials.

```python
import os
import shutil
import signal
import subprocess
import sys
from pathlib import Path
from tempfile import TemporaryDirectory

def run(arguments, environment, timeout):
    with subprocess.Popen(arguments, env=environment, start_new_session=True) as process:
        try:
            result = process.wait(timeout=timeout)
        finally:
            try:
                os.killpg(process.pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
        if result:
            raise subprocess.CalledProcessError(result, arguments)

with TemporaryDirectory(prefix="vhs-home-") as home:
    fonts = Path(home) / ("Library/Fonts" if sys.platform == "darwin" else ".local/share/fonts")
    fonts.mkdir(parents=True)
    shutil.copy2(sys.argv[1], fonts)
    environment = {
        "HOME": home, "XDG_CONFIG_HOME": f"{home}/.config", "XDG_CACHE_HOME": f"{home}/.cache",
        "PATH": os.environ["PATH"], "TERM": "xterm-256color", "LANG": "C.UTF-8",
        "TZ": "UTC", "PS1": "$ ", "HISTFILE": os.devnull,
    }
    run(["vhs", "validate", "demo.tape"], environment, 15)
    run(["vhs", "demo.tape"], environment, 120)
```

### 4. Inspect frames and retain sources

- Check opening, output, and final frames for legibility, clipping, font fallback, leaks, and pacing.
- Keep a short `Sleep` after `Screenshot` (captured on the next frame) and confirm the PNG exists.
- Commit `.tape`, `theme.tape`, synthetic fixtures, and static or text fallbacks alongside exports, recording tool and theme versions.

## Gotchas

### Execution and isolation

- **Tapes execute code**: Audit `Type`, `Source`, `Env`, and `Output` in external tapes (`Hide` suppresses frames, not side effects).
- **Scrub inherited env**: Pass an explicit `env` dict so `BASH_ENV`, prompt hooks, and secrets stay out.
- **Pre-resolve mise binaries**: Because overriding `HOME` hides `~/.config/mise/config.toml` and breaks mise shims like `vhs` and `ffmpeg`, pre-resolve real tool directories into `PATH` via `mise exec -- ...` or `dirname "$(which vhs ffmpeg)"` before calling `record.py`.
- **Never publish implicitly**: `vhs publish`, `--publish`, and `vhs serve` expose assets or ports and require separate authorization.

### Rendering and fonts

- **Keep the final frame readable without scroll-off**: Prefer compact flags like `--json`, `Set Margin 14`, and `Set MarginFill "#F1F3F4"` (matching light themes on both light and dark GitHub backgrounds) so every command remains visible at the end of the GIF.
- **Verify fonts explicitly**: Diagnose missing fonts via `fc-match`, and never accept an unintended fallback or partial render as success.

## Documentation

- [VHS commands and prerequisites](https://github.com/charmbracelet/vhs)
- [VHS releases](https://github.com/charmbracelet/vhs/releases)
- [FFmpeg](https://ffmpeg.org/documentation.html)
