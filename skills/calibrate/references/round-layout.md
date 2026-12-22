# Calibration Round Layout, Mode B Diffs, and Gotchas

Archive layout and edge-case rules for [calibrate](../SKILL.md).

## Round Archive Layout

- Save every round to `.agents/calibrations/YYYY-MM-DD_<slug>/` (append `-2` or `-HHMM` on collision).
- Keep `PROMPT.md`, `FEEDBACK.md`, `LOG.md`, and previews (`1A`-`1C`, `2A`, optional `links.html`) at root, with `sources/` and `assets/` below.
- Scan recent `FEEDBACK.md` and `LOG.md` before starting a new round.
- Never build `index.html` or `gallery.html`.
- Serve the plain directory listing bound strictly to `127.0.0.1` and share a comparison table (framing, warmth, density) above `http://127.0.0.1:<PORT>/`.

## Mode B: Human-Edit Diff Calibration

- Pair an AI draft with sent copy (`draft.md` vs `sent.md`) inside `sources/`.
- Diff across four axes: cut noise, voice rephrasing, reordered focus, and out-of-place leaks.
- Log sanitized lessons in `FEEDBACK.md` and `LOG.md`.

## Gotchas

- **Git ignore vs dprint**: `.agents/calibrations/` is in `~/.config/git/ignore`, and `DPRINT_GLOBAL_GITIGNORE=1` (managed by `dot`) makes dprint skip local calibration folders without per-repo excludes.
- **Vale inside `.agents/calibrations/`**: `~/.config/vale/.vale.ini` skips `**/.agents/{calibrations,prompts,tmp}/**` during repo scans, so run Vale from inside the round folder or via `--ext=.<ext> < <file>` so relative paths are linted.
- **UTF-8 HTML previews**: `http.server` omits `charset=utf-8` and mangles accents, so wrap preview `.html` in `<!doctype html><meta charset="utf-8">` and keep bare Gmail fragments in `sources/`.
- **Parallel isolation (`//`)**: Touch only your dated folder, delete only your tagged drafts, never send mail or post to Chat, and keep client data out of public repos.

```bash
# lint calibration files ignored by default repo scans:
(cd .agents/calibrations/YYYY-MM-DD_<slug> && vale --no-global --config ~/.config/vale/.vale.ini <files>)
```
