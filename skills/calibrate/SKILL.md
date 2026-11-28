---
name: calibrate
description: "Calibrate voice, layout, and tone across real deliverables (slice-first variants, human-edit diffs, blind smoke test) and promote general principles (/calibrate)."
license: MIT
metadata:
  kind: task
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/calibrate
  created: "2026-11-28"
  updated: "2026-11-28"
---

# Calibrate Style, Voice, and Visuals

Run calibration rounds on real deliverables (slides, docs, sheets, emails, chat, READMEs, PRs, proposals) so outputs match the author's voice and reader. Distill critiques into principles, concrete gotchas, and "show, don't tell" examples (never rigid templates), archive every round locally, and verify transfer with a blind smoke test.

## Core Principles

1. **Align before generating (Step 0 pushback)**: ask 2 to 4 crisp questions upfront on audience knowledge, decision/goal, provable facts vs items to measure, and language/register (`tu`/`vous` in French). Never waste a round on unconfirmed assumptions.
1. **Minimize review fatigue (slice first, right-size variants)**: on big decks, docs, or sheets, calibrate a **vertical slice first** (3 hardest slides, Page 1 of a doc, or the `Overview` tab), then expand only the chosen winner into one full draft (`2A`). Use **3 variants** (`1A`/`1B`/`1C`) for uncalibrated channels, **2 A/B variants** (`1A`/`1B`) on calibrated channels, or **Mode B (human-edit diff)** on real sent work for zero mock fatigue.
1. **Generalize without overfitting**: capture the _why_ behind preferences as global or per-surface gotchas plus positive/negative examples rather than rigid templates or word lists.
1. **Stay clean, traceable, and parallel-safe (`//`)**: save rounds in `.agents/calibrations/YYYY-MM-DD_<slug>/` (append `-2` or `-HHMM` on collision; never overwrite). Keep only `PROMPT.md`, `FEEDBACK.md`, `LOG.md`, and version-first previews (`1A`, `1B`, `1C`, `2A`; plus `links.html` for live Workspace URLs) at root; store sources in `sources/` and renders/diagrams/charts in `assets/`. Scan recent `FEEDBACK.md` and `LOG.md` first so the user never repeats critiques.
1. **Plain directory listing on a random port**: never build `index.html` or `gallery.html` pages. Serve the folder via `python3 -m http.server 0` (`IsDaemon: true`) and print a **3-row comparison table** (framing, warmth, density) above the clickable `http://127.0.0.1:<PORT>/` URL.

## Workflow

### Mode A: Variant Round (Slice-First on Big Deliverables)

1. **Scope and record**: resolve Step 0 questions, save the brief to `PROMPT.md`, and validate `/draft` (`DRAFT`-stamped) before `/write` on big decks, docs, and sheets.
1. **Generate variants (`1A`/`1B`/`1C` or `1A`/`1B`)**: vary framing, warmth, density, and layout mix inside `.agents/calibrations/YYYY-MM-DD_<slug>/`, keeping PDF/HTML previews at root, sources in `sources/`, and assets in `assets/` (tag Gmail drafts `[cal:<slug> 1A]`; keep Drive sheets private `DRAFT`).
1. **Verify and serve**: lint via Vale stdin (`--ext=.html` or `.md`), inspect PNGs/PDFs visually, launch the daemon server, and share the summary table + URL:

   ```bash
   python3 -m http.server 0 --bind 127.0.0.1 --directory .agents/calibrations/YYYY-MM-DD_<slug>
   ```

1. **Log and converge (`2A`)**: record exact feedback in `FEEDBACK.md` immediately, expand the winner into `2A.<ext>` (keeping `1A`–`1C` intact), write the file map and lessons in `LOG.md`, then stop your server and delete only your temporary Workspace drafts after approval.

### Mode B: Human-Edit Diff Calibration (Lowest Fatigue)

When the user pairs an AI draft with what they edited and sent (`draft.md` vs `sent.md`), save the anonymized pair in `sources/`, diff across **cut noise**, **voice rephrasing**, **reordered focus**, and **out-of-place leaks**, and log sanitized lessons in `FEEDBACK.md` and `LOG.md`.

## Promote, Verify, and Commit

1. **Route cleanly**: re-read target files fresh, then promote lessons to one canonical owner (`dot_agents/AGENTS.md`, owning skill, granular `humanize/references/examples/<channel>.md`, template, or `fmind-review-*`) via [lesson-learned](../skillify/references/lesson-learned.md) within budgets (`dot context --source . --project .` and `mise run check:skills`).
1. **Blind smoke test**: run a fresh subagent (`self`) reading only the updated files on a _different_ synthetic topic, verify renders/Vale, and run `fmind-review-human` (plus `fmind-review-visuals` on rendered assets).
1. **Apply and commit locally**: run `chezmoi apply` on updated targets, then create one scoped Conventional Commit ([git-delivery](../git-delivery/SKILL.md)) staging only paths edited by this round. Never push without approval.

## Gotchas

- **Git ignore vs `dprint`**: `.agents/calibrations/` is ignored globally in `~/.config/git/ignore` (verify via `git check-ignore`, else use a `umask 077` temp dir), **but `dprint` ignores global gitignore**; exclude `.agents/calibrations/**` in repo `dprint.json`.
- **Vale inside `.agents/`**: lint calibration drafts via stdin (`vale --no-global --config ~/.config/vale/.vale.ini --ext=.html < 1A.html`).
- **UTF-8 local HTML previews**: `http.server` omits `charset=utf-8`, mangling French accents (`cÃ´tÃ©`); wrap preview `.html` files in `<!doctype html><meta charset="utf-8">` and keep bare Gmail fragments in `sources/`.
- **Zero BS metrics or emojis**: never invent unprovable numbers even in drafts, and keep zero emojis everywhere (including Chat).
- **Parallel isolation (`//`)**: touch only your dated folder, delete only your tagged draft IDs, never send mail or post to Chat, and keep client data out of public repos.

## Documentation

- Companions: [humanize](../humanize/SKILL.md), [draft](../draft/SKILL.md), [write](../write/SKILL.md), [skillify](../skillify/SKILL.md), [git-delivery](../git-delivery/SKILL.md), [diagrams-as-code](../diagrams-as-code/SKILL.md), [subagent](../subagent/SKILL.md).
