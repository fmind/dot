---
name: calibrate
description: "Calibrate voice, layout, and tone with slice variants, edit diffs, and promote lessons (/calibrate)."
license: MIT
metadata:
  kind: task
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/calibrate
  created: "2026-11-28"
  updated: "2026-12-04"
---

# Calibrate Style, Voice, and Visuals

Calibrate deliverables (slides, docs, sheets, emails, chat, READMEs, PRs, proposals) to the author's voice and reader. Distill critiques into principles, gotchas, and examples (never rigid templates), archive rounds locally, and run a blind smoke test. Baseline rules: [humanize](../humanize/SKILL.md).

## Core Principles

1. **Align first (Step 0)**: confirm audience, goal, provable facts, and register per [humanize](../humanize/SKILL.md#align-first--offer-variants) before generating variants.
1. **Minimize review fatigue**: on large deliverables, calibrate a **vertical slice first** (3 hardest slides, doc Page 1, or `Overview` tab), then expand the winner to `2A`. Offer **3+ variants** (`1A`/`1B`/`1C`, ...) or **Mode B (human-edit diff)** on sent work.
1. **Generalize without overfitting**: capture the _why_ as single-owner principles, gotchas, or examples in [humanize](../humanize/SKILL.md), never duplicate rules or word lists.
1. **Keep rounds clean (`//`)**: save to `.agents/calibrations/YYYY-MM-DD_<slug>/` (append `-2`/`-HHMM` on collision). Keep `PROMPT.md`, `FEEDBACK.md`, `LOG.md`, and previews (`1A`-`1C`, `2A`, optional `links.html`) at root, and put `sources/` and `assets/` below. Scan recent `FEEDBACK.md` and `LOG.md` first.
1. **Plain directory listings**: never build `index.html` or `gallery.html`. Run `python3 -m http.server 0` (`IsDaemon: true`) with a **3-row comparison table** (framing, warmth, density) above `http://127.0.0.1:<PORT>/`.

## Workflow

### Mode A: Variant Round (Slice-First on Big Deliverables)

1. **Scope and record**: resolve Step 0, save `PROMPT.md`, and validate `/draft` (`DRAFT`-stamped) before `/write` on big decks, docs, and sheets.
1. **Generate variants (`1A`/`1B`/`1C`, 3+ distinct directions)**: vary framing, warmth, density, and layout in `.agents/calibrations/YYYY-MM-DD_<slug>/`. Tag Gmail drafts `[cal:<slug> 1A]`, and keep Drive sheets private as `DRAFT`.
1. **Verify and serve**: lint with `vale --no-global --config ~/.config/vale/.vale.ini <files>`, inspect PNGs/PDFs, start the daemon server, and share the table + URL:

   ```bash
   python3 -m http.server 0 --bind 127.0.0.1 --directory .agents/calibrations/YYYY-MM-DD_<slug>
   ```

1. **Log and converge (`2A`)**: log feedback in `FEEDBACK.md`, expand winner to `2A.<ext>` (keeping `1A`-`1C`), record file map and lessons in `LOG.md`, stop server, and delete only temporary Workspace drafts after approval.

### Mode B: Human-Edit Diff Calibration (Lowest Fatigue)

Pair an AI draft with sent copy (`draft.md` vs `sent.md`) in `sources/`, diff across **cut noise**, **voice rephrasing**, **reordered focus**, and **out-of-place leaks**, and log sanitized lessons in `FEEDBACK.md` and `LOG.md`.

## Promote, Verify, and Commit

1. **Promote to one owner**: re-read targets, then promote lessons to one canonical owner (`humanize/references/examples/<channel>.md`, skill, template, or reviewer) via [lesson-learned](../skillify/references/lesson-learned.md) within budgets (`dot context --source . --project .`, `mise run check:skills`).
1. **Blind smoke test**: run a fresh subagent (`self`) reading only updated files on a _different_ synthetic topic, check renders and Vale, and run `fmind-review-human` (+ `fmind-review-visuals` on renders).
1. **Apply and commit**: run `chezmoi apply`, then make one scoped Conventional Commit ([git-delivery](../git-delivery/SKILL.md)) staging only this round's paths. Never push without approval.

## Gotchas

- **Git ignore vs `dprint`**: `.agents/calibrations/` is in `~/.config/git/ignore`, **but `dprint` ignores global gitignore**. Exclude `.agents/calibrations/**` in `dprint.json`.
- **Vale inside `.agents/calibrations/`**: pass `--no-global --config ~/.config/vale/.vale.ini <file>` when a repo `.vale.ini` skips local calibration archives.
- **UTF-8 HTML previews**: `http.server` omits `charset=utf-8`, mangling accents. Wrap preview `.html` in `<!doctype html><meta charset="utf-8">` and keep bare Gmail fragments in `sources/`.
- **Parallel isolation (`//`)**: touch only your dated folder, delete only your tagged drafts, never send mail or post to Chat, and keep client data out of public repos.

## Documentation

- Companions: [humanize](../humanize/SKILL.md), [draft](../draft/SKILL.md), [write](../write/SKILL.md), [skillify](../skillify/SKILL.md), [git-delivery](../git-delivery/SKILL.md), [diagrams-as-code](../diagrams-as-code/SKILL.md), [subagent](../subagent/SKILL.md).
