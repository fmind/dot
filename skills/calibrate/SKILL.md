---
name: calibrate
description: "Calibrate voice, layout, and tone with slice variants, edit diffs, and promote lessons (/calibrate)."
---

# Calibrate Style, Voice, and Visuals

Calibrate slides, docs, sheets, emails, chat, READMEs, PRs, and proposals to the author's voice and reader.

Distill critiques into single-owner principles, gotchas, and examples (never rigid templates), archive rounds locally, and run a blind smoke test.

Baseline rules live in [humanize](../humanize/SKILL.md).

## Core Principles

### Alignment and slices

- **Align first (Step 0)**: Confirm audience, goal, provable facts, and register per [humanize](../humanize/SKILL.md#align-first--offer-variants) before generating variants.
- **Calibrate slices first**: On large deliverables, calibrate a vertical slice first (3 hardest slides, doc Page 1, or `Overview` tab), then expand the winner to `2A`.
- **Offer distinct choices**: Offer 3+ variants (`1A`/`1B`/`1C`) or Mode B (human-edit diff) on sent work to reduce review fatigue.

### Generalization and isolation

- **Generalize without overfitting**: Capture the _why_ as single-owner principles, gotchas, or examples in [humanize](../humanize/SKILL.md), and never duplicate rules or word lists.
- **Keep rounds clean and isolated (`//`)**: Follow [round-layout](references/round-layout.md) for `.agents/calibrations/YYYY-MM-DD_<slug>/`, plain `127.0.0.1` directory listings (no `index.html`), UTF-8 HTML previews, and parallel isolation.

## Workflow

Steps 1 to 5 cover Mode A (variant round).

For Mode B (human-edit diff on sent work), pair `draft.md` and `sent.md` per [round-layout](references/round-layout.md).

### 1. Scope and record

- Resolve Step 0 and save `PROMPT.md` in `.agents/calibrations/YYYY-MM-DD_<slug>/`.
- Validate `/draft` (`DRAFT`-stamped) before `/write` on big decks, docs, and sheets.

### 2. Generate 3+ distinct variants

- Create `1A`, `1B`, `1C` (or more) varying framing, warmth, density, and layout.
- Tag Gmail drafts `[cal:<slug> 1A]` and keep Drive sheets private as `DRAFT`.

### 3. Verify and serve previews

- Lint drafts with Vale, inspect rendered PNGs and PDFs, start a localhost server, and share the comparison table plus URL.

```bash
(cd .agents/calibrations/YYYY-MM-DD_<slug> && vale --no-global --config ~/.config/vale/.vale.ini <files>)
python3 -m http.server 0 --bind 127.0.0.1 --directory .agents/calibrations/YYYY-MM-DD_<slug>
```

### 4. Log feedback and converge (`2A`)

- Record feedback in `FEEDBACK.md`, expand the winning slice to `2A.<ext>` while keeping `1A`-`1C`, and log the file map and lessons in `LOG.md`.
- Stop the local server, and delete only temporary Workspace drafts after approval.

### 5. Promote, smoke-test, and commit

- Re-read target files, then promote lessons to one canonical owner (`humanize/references/examples/<channel>.md`, skill, template, or reviewer) via [lesson-learned](../skillify/references/lesson-learned.md) within context budgets.
- Run a fresh blind subagent reading only updated files on a _different_ synthetic topic, verify renders and Vale, and run `fmind-review-human` (plus `fmind-review-visuals` on renders).
- Apply dotfiles when editing a dotfile repo, then create one scoped Conventional Commit ([git-delivery](../git-delivery/SKILL.md)) staging only this round's paths, and never push without approval.

```bash
dot context --project .
# when editing fmind/dot:
dot context --source . --project .
mise run check:skills
mise run apply
```

## Documentation

- [Round layout, Mode B diffs, and gotchas](references/round-layout.md)
- [humanize](../humanize/SKILL.md)
- [draft](../draft/SKILL.md)
- [write](../write/SKILL.md)
- [skillify](../skillify/SKILL.md)
- [git-delivery](../git-delivery/SKILL.md)
- [diagrams-as-code](../diagrams-as-code/SKILL.md)
- [subagent](../subagent/SKILL.md)
