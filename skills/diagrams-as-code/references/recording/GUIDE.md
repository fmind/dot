---
name: recording
description: "Record reproducible, isolated terminal demos with VHS and FFmpeg."
---

# Reproducible Terminal Recordings

Record executable terminal demos with [VHS](https://github.com/charmbracelet/vhs) and FFmpeg.

## Workflow

### 1. Pretest fixtures and preflight tools

- Run the demonstrated command in a disposable directory and verify its exit code, since VHS typing a command does not check success.
- VHS and FFmpeg render natively via CVT without `ttyd` or headless Chromium on Linux and macOS.
- Verify the target binary and exact font (`vhs validate` checks syntax only), and pass `-nostdin` to FFmpeg in non-interactive scripts.

```bash
# Pin in projects when adopting VHS: mise use --pin vhs ffmpeg
vhs --version
ffmpeg -version
fc-match -f '%{file}' 'GoogleSansCode Nerd Font Mono'
```

### 2. Adapt the tape and theme

- Adapt [demo.tape](templates/demo.tape) with dimensions, font, typing speed, and bounded `Wait` on observable output under an outer timeout.
- Copy the Fmind VHS theme or write one `Set Theme {...}` line with customer ANSI colors from [fmind/theme](https://github.com/fmind/theme).

```bash
cp ~/.agents/themes/vhs/fmind.tape theme.tape
```

### 3. Supervise in a clean HOME

- Copy the font files into a temp `HOME` font dir (`~/.local/share/fonts` on Linux, `~/Library/Fonts` on macOS) and run under `env -i` and `timeout`.
- On macOS without `timeout`, substitute `gtimeout` or Python `subprocess.run(..., timeout=secs)`.

```bash
mise exec -- sh -eu -c '
  tmp_home="$(mktemp -d)"; trap "rm -rf -- \"$tmp_home\"" EXIT
  font_dir="$tmp_home/.local/share/fonts"; [ "$(uname -s)" = Darwin ] && font_dir="$tmp_home/Library/Fonts"
  mkdir -p "$font_dir" && cp "$(dirname "$1")"/*.ttf "$font_dir/"
  clean_path="$(dirname "$(command -v vhs)"):$(dirname "$(command -v ffmpeg)"):$(dirname "$(command -v python3)"):/usr/bin:/bin"
  timeout 15 env -i HOME="$tmp_home" XDG_CONFIG_HOME="$tmp_home/.config" XDG_CACHE_HOME="$tmp_home/.cache" PATH="$clean_path" TERM="xterm-256color" LANG="C.UTF-8" TZ="UTC" PS1="$ " HISTFILE=/dev/null vhs validate "$2"
  timeout 120 env -i HOME="$tmp_home" XDG_CONFIG_HOME="$tmp_home/.config" XDG_CACHE_HOME="$tmp_home/.cache" PATH="$clean_path" TERM="xterm-256color" LANG="C.UTF-8" TZ="UTC" PS1="$ " HISTFILE=/dev/null vhs "$2"
' _ <font-file> demo.tape
```

### 4. Inspect frames and retain sources

- Check opening, output, and final frames for legibility, clipping, font fallback, leaks, and pacing.
- Keep a short `Sleep` after `Screenshot` (captured on the next frame) and confirm the PNG exists.
- Commit `.tape`, `theme.tape`, synthetic fixtures, and static or text fallbacks beside exports.

## Gotchas

- **Tapes execute code**: Audit `Type`, `Source`, `Env`, and `Output` in external tapes (`Hide` suppresses frames, not side effects).
- **Scrub inherited env**: Pass an explicit `env` dict so `BASH_ENV`, prompt hooks, and secrets stay out.
- **Pre-resolve mise binaries**: Overriding `HOME` breaks mise shims, so add `$(dirname "$(command -v python3)")` and any target CLI dir to `clean_path`.
- **Never publish implicitly**: `vhs publish`, `--publish`, and `vhs serve` expose assets or ports and require separate authorization.
- **Avoid final-frame scroll-off**: Use `--json`, `Set Margin 14`, and `Set MarginFill "#F1F3F4"` so commands stay legible on light and dark backgrounds.
- **Verify fonts explicitly**: Diagnose missing fonts with `fc-match`, and never accept an unintended fallback or partial render as success.
