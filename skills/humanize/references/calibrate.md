---
name: calibrate
description: "Calibrate voice, layout, and tone with slice variants, edit diffs, and promote lessons."
---

# Calibrate Style, Voice, and Visuals

Use this guide only for explicit style-calibration workshops (for ordinary deliverable drafting with open framing, share a brief inline outline instead).

Distill critiques into single-owner principles, gotchas, and examples (never rigid templates) and archive rounds locally.

Baseline rules and the canonical Vale command live in [humanize](../SKILL.md#align--pre-send-gate).

## Core principles

- **Align first (Step 0)**: Confirm audience, goal, provable facts, and register before generating variants.
- **Calibrate slices first**: On large deliverables, calibrate a vertical slice first (3 hardest slides, doc Page 1, or `Overview` tab), then expand the winner to `2A`.
- **Offer distinct choices**: Present 3+ variants (`1A`/`1B`/`1C`) in Mode A, or pair `draft.md` and `sent.md` in Mode B for sent work.
- **Generalize without overfitting**: Capture the _why_ as single-owner principles, gotchas, or examples in [humanize](../SKILL.md) instead of duplicating word lists.

## Workflow (Mode A: variants)

### 1. Scope and record

- Resolve Step 0 and save `PROMPT.md` in `.agents/calibrations/YYYY-MM-DD_<slug>/` (append `-2` or `-HHMM` on collision).
- Scan recent `FEEDBACK.md` and `LOG.md` first, and validate a `DRAFT`-stamped version per [write](../../write/SKILL.md#drafting--finalizing) before finalizing big deliverables.

### 2. Generate 3+ distinct variants

- Create `1A`, `1B`, `1C` (or more) varying framing, warmth, density, and layout.
- Tag Gmail drafts `[cal:<slug> 1A]` and keep Drive files private as `DRAFT`.

### 3. Verify and serve previews

- Lint drafts with Vale from inside the round folder, inspect rendered PNGs and PDFs, and never create `index.html` or `gallery.html`.
- When previewing local HTML or PNG renders interactively, serve the plain directory listing on `127.0.0.1` and share a comparison table (framing, warmth, density) above `http://127.0.0.1:<PORT>/` (skip the local server for plain Markdown or headless sessions).

```bash
(cd .agents/calibrations/YYYY-MM-DD_<slug> && vale --no-global --config ~/.config/vale/.vale.ini <files>)
python3 -I -m http.server 0 --bind 127.0.0.1 --directory .agents/calibrations/YYYY-MM-DD_<slug>
```

### 4. Log feedback and converge (`2A`)

- Record feedback in `FEEDBACK.md`, expand the winning slice to `2A.<ext>` while keeping `1A`-`1C`, and log the file map and lessons in `LOG.md`.
- Stop the local server, and delete only temporary Workspace drafts after approval.

### 5. Promote lessons when requested

- When promoting durable rules to skills or `AGENTS.md`, route edits to one canonical owner via [lesson-learned](../../skillify/references/lesson-learned.md).
- Run a blind synthetic smoke test, reviewer subagents (`fmind-review-human` / `fmind-review-visuals`), or a scoped Conventional Commit only when explicitly requested or modifying shared skill rules (never push without approval).

## Round layout & Mode B diffs

- **Root artifacts**: Keep `PROMPT.md`, `FEEDBACK.md`, `LOG.md`, and previews (`1A`-`1C`, `2A`, optional `links.html`) at root, with `sources/` and `assets/` below.
- **Mode B (human-edit diff)**: Pair `draft.md` and `sent.md` inside `sources/`, diffing cut noise, voice rephrasing, reordered focus, and leaks.
- **Lesson logs**: Record sanitized lessons in `FEEDBACK.md` and `LOG.md`.

## Gotchas

- **Git ignore vs dprint**: `.agents/calibrations/` is in `~/.config/git/ignore`, and `DPRINT_GLOBAL_GITIGNORE=1` skips local rounds without per-repo excludes (run Vale per [humanize](../SKILL.md#align--pre-send-gate)).
- **UTF-8 HTML previews**: `http.server` omits `charset=utf-8` and mangles accents, so wrap preview `.html` in `<!doctype html><meta charset="utf-8">` and keep bare Gmail fragments in `sources/`.
- **Parallel isolation (`//`)**: Touch only your dated folder, delete only your tagged drafts, never send mail or post to Chat, and keep client data out of public repos.
- **Preserve promoted rules on cleanup**: Before compressing or deleting rules in [humanize](../SKILL.md), [examples](examples.md), or `fmind-review-human`, scan `.agents/calibrations/*/FEEDBACK.md` so promoted voice, proof, and sourcing lessons are never dropped silently.
