---
name: calibrate
description: "Calibrate voice, layout, and tone with slice variants, edit diffs, and promote lessons."
---

# Calibrate Style, Voice, and Visuals

Calibrate slides, docs, sheets, emails, chat, READMEs, PRs, and proposals to the author's voice and reader.

Distill critiques into single-owner principles, gotchas, and examples (never rigid templates), archive rounds locally, and run a blind smoke test.

Baseline rules and the canonical Vale command live in [humanize](../SKILL.md#align--pre-send-gate).

## Core Principles

- **Align first (Step 0)**: Confirm audience, goal, provable facts, and register before generating variants.
- **Calibrate slices first**: On large deliverables, calibrate a vertical slice first (3 hardest slides, doc Page 1, or `Overview` tab), then expand the winner to `2A`.
- **Offer distinct choices**: Present 3+ variants (`1A`/`1B`/`1C`) in Mode A, or pair `draft.md` and `sent.md` in Mode B for sent work.
- **Generalize without overfitting**: Capture the _why_ as single-owner principles, gotchas, or examples in [humanize](../SKILL.md) instead of duplicating word lists.

## Workflow (Mode A: Variants)

### 1. Scope and record

- Resolve Step 0 and save `PROMPT.md` in `.agents/calibrations/YYYY-MM-DD_<slug>/` (append `-2` or `-HHMM` on collision).
- Scan recent `FEEDBACK.md` and `LOG.md` first, and validate [write/draft](../../write/references/draft.md) (`DRAFT`-stamped) before [write](../../write/SKILL.md) on big deliverables.

### 2. Generate 3+ distinct variants

- Create `1A`, `1B`, `1C` (or more) varying framing, warmth, density, and layout.
- Tag Gmail drafts `[cal:<slug> 1A]` and keep Drive sheets private as `DRAFT`.

### 3. Verify and serve previews

- Lint drafts with Vale from inside the round folder, inspect rendered PNGs and PDFs, and never create `index.html` or `gallery.html`.
- Serve the plain directory listing on `127.0.0.1` and share a comparison table (framing, warmth, density) above `http://127.0.0.1:<PORT>/`.

```bash
(cd .agents/calibrations/YYYY-MM-DD_<slug> && vale --no-global --config ~/.config/vale/.vale.ini <files>)
python3 -I -m http.server 0 --bind 127.0.0.1 --directory .agents/calibrations/YYYY-MM-DD_<slug>
```

### 4. Log feedback and converge (`2A`)

- Record feedback in `FEEDBACK.md`, expand the winning slice to `2A.<ext>` while keeping `1A`-`1C`, and log the file map and lessons in `LOG.md`.
- Stop the local server, and delete only temporary Workspace drafts after approval.

### 5. Promote, smoke-test, and commit

- Re-read target files and promote lessons to one canonical owner via [lesson-learned](../../skillify/references/lesson-learned.md) within context budgets.
- Run a fresh blind subagent on a _different_ synthetic topic, verify renders and Vale, and run `fmind-review-human` (`fmind-review-visuals` on renders).
- Apply dotfiles when relevant, create one scoped Conventional Commit per [git-delivery](../../git-delivery/SKILL.md), and never push without approval.

```bash
dot context --project .
# when editing fmind/dot:
dot context --source . --project .
mise run check:agents
mise run apply
```

## Round Layout & Mode B Diffs

- **Root artifacts**: Keep `PROMPT.md`, `FEEDBACK.md`, `LOG.md`, and previews (`1A`-`1C`, `2A`, optional `links.html`) at root, with `sources/` and `assets/` below.
- **Mode B (human-edit diff)**: Pair `draft.md` and `sent.md` inside `sources/`, diffing cut noise, voice rephrasing, reordered focus, and leaks.
- Log sanitized lessons in `FEEDBACK.md` and `LOG.md`.

## Gotchas

- **Git ignore vs dprint**: `.agents/calibrations/` is in `~/.config/git/ignore`, and `DPRINT_GLOBAL_GITIGNORE=1` skips local rounds without per-repo excludes.
- **Vale skips calibrations**: Repo scans skip `**/.agents/{calibrations,prompts,tmp}/**`, so run Vale from inside the round folder or via `--ext=.<ext> < <file>`.
- **UTF-8 HTML previews**: `http.server` omits `charset=utf-8` and mangles accents.
- Wrap preview `.html` in `<!doctype html><meta charset="utf-8">` and keep bare Gmail fragments in `sources/`.
- **Parallel isolation (`//`)**: Touch only your dated folder, delete only your tagged drafts, never send mail or post to Chat, and keep client data out of public repos.
