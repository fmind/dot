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

- Confirm the `fc-match` font family before accepting fallbacks, then copy the font into a clean temporary `HOME` and run `vhs` with `env -i` and bounded `timeout` via `mise exec`.

```bash
mise exec -- sh -eu -c '
  font="$1"; tape="$2"
  vhs_bin="$(command -v vhs)"; ffmpeg_bin="$(command -v ffmpeg)"
  timeout_bin="$(command -v timeout || command -v gtimeout || true)"
  py_bin="$(command -v python3)"
  run_bounded() {
    secs="$1"; shift
    if [ -n "$timeout_bin" ]; then
      "$timeout_bin" "$secs" "$@"
    else
      "$py_bin" -I -c "import subprocess, sys; raise SystemExit(subprocess.run(sys.argv[2:], timeout=int(sys.argv[1])).returncode)" "$secs" "$@"
    fi
  }
  tmp_home="$(mktemp -d)"; trap "rm -rf -- \"$tmp_home\"" EXIT
  font_dir="$tmp_home/.local/share/fonts"
  [ "$(uname -s)" = "Darwin" ] && font_dir="$tmp_home/Library/Fonts"
  mkdir -p "$font_dir" && cp "$(dirname "$font")"/*.ttf "$font_dir/"
  clean_path="$(dirname "$vhs_bin"):$(dirname "$ffmpeg_bin"):$(dirname "$py_bin"):/usr/bin:/bin"
  lang="C.UTF-8"; [ "$(uname -s)" = "Darwin" ] && lang="en_US.UTF-8"
  run_bounded 15 env -i HOME="$tmp_home" XDG_CONFIG_HOME="$tmp_home/.config" XDG_CACHE_HOME="$tmp_home/.cache" \
    PATH="$clean_path" TERM="xterm-256color" LANG="$lang" TZ="UTC" PS1="$ " HISTFILE=/dev/null \
    "$vhs_bin" validate "$tape"
  run_bounded 120 env -i HOME="$tmp_home" XDG_CONFIG_HOME="$tmp_home/.config" XDG_CACHE_HOME="$tmp_home/.cache" \
    PATH="$clean_path" TERM="xterm-256color" LANG="$lang" TZ="UTC" PS1="$ " HISTFILE=/dev/null \
    "$vhs_bin" "$tape"
' _ <font-file> demo.tape
```

### 4. Inspect frames and retain sources

- Check opening, output, and final frames for legibility, clipping, font fallback, leaks, and pacing.
- Keep a short `Sleep` after `Screenshot` (captured on the next frame) and confirm the PNG exists.
- Commit `.tape`, `theme.tape`, synthetic fixtures, and static or text fallbacks alongside exports, recording tool and theme versions.

## Gotchas

### Execution and isolation

- **Tapes execute code**: Audit `Type`, `Source`, `Env`, and `Output` in external tapes (`Hide` suppresses frames, not side effects).
- **Scrub inherited env**: Pass an explicit `env` dict so `BASH_ENV`, prompt hooks, and secrets stay out.
- **Pre-resolve mise binaries**: Overriding `HOME` hides `~/.config/mise/config.toml` and breaks mise shims, so include `$(dirname "$py_bin")` and any target CLI directory in `clean_path`.
- **Never publish implicitly**: `vhs publish`, `--publish`, and `vhs serve` expose assets or ports and require separate authorization.

### Rendering and fonts

- **Keep the final frame readable without scroll-off**: Prefer compact flags like `--json`, `Set Margin 14`, and `Set MarginFill "#F1F3F4"` so every command remains visible on light and dark GitHub backgrounds.
- **Verify fonts explicitly**: Diagnose missing fonts with `fc-match`, and never accept an unintended fallback or partial render as success.

## Documentation

- [VHS commands and prerequisites](https://github.com/charmbracelet/vhs)
- [VHS releases](https://github.com/charmbracelet/vhs/releases)
- [FFmpeg](https://ffmpeg.org/documentation.html)
