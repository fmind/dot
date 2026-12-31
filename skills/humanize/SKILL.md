---
name: humanize
description: "Write, simplify, and calibrate human-facing prose across email, chat, briefs, docs, PRs, and slides."
---

# Humanize

Human-facing voice, clarity, and restraint across chat, email, PRs, briefs, docs, proposals, slides, sheets, and posts.

Use these rules and [examples](references/examples.md) as adaptive principles, never rigid templates.

## Core principles

### Reader, context, and voice

- **Adapt to reader and channel**: Match audience, language, and register (`tu` or `vous`), picking structure from [reader lenses](references/examples.md#reader-lenses) instead of forcing one template across channels.
- **Onboard concepts first**: Keep only concepts that serve this reader, frame the big picture before mechanics, and define unfamiliar terms, acronyms, or metrics on first mention (or add a short **Glossary**).
- **Prefer subtraction**: Cut every sentence, bullet, or boilerplate section that does not change the reader's understanding or decision, skipping bullets on a single simple thought.
- **Synthesize insight**: State what changed, why it matters against a baseline, and the concrete ask in 2 to 3 points instead of narrating your trail or listing flat facts.
- **Keep a calm voice**: Write plain words, active verbs, and concrete nouns without hype, flattery, emojis, em dashes, middots, or semicolons.
- **French typography**: In French prose, use a non-breaking space (`&nbsp;` in HTML, `\u00A0` in text) before `?`, `!`, `:`, `;`, and `€`, plus between numbers and units (`jours`, `mois`, `ans`, `min`).

### Proof, restraint, and sourcing

- **Never invent proof**: Never fabricate metrics, savings, ROI, dates, or commitments, marking missing inputs with placeholders (`[TARGET]`, `[DATE - TBC]`, `[$ TBC]`) and pairing risks with safeguards.
- **Select 1 to 3 decision metrics**: Pair every highlighted figure with a baseline or plain-English meaning, moving secondary telemetry to a thread reply or bottom table.
- **Reserve backticks for code**: Keep product names, metrics, environments, and ticket or CVE IDs in plain text, using backticks strictly for literal commands, flags, file paths, or code.
- **Keep prompts silent**: Treat user prompts, revision requests (`make it less verbose`, `shorter`, `for execs`), scope notes, and search logs as silent steering, never echoing them in titles or prose per [leaks](references/examples.md#out-of-place-and-prompt-leak-examples-all-surfaces).
- **Link claims and cite sources**: Link internal sections and substantiating external sources by human name on first mention, use footnotes or speaker notes when inline links clutter flow, and close analytical deliverables with **Sources** (`* Title: link` bullets on docs, `Sources` tab on sheets) even when internal data is synthetic.
- **Keep layout airy**: Use short titles, 1 to 2 sentence paragraphs, bold leads, supported visual semantics (`~/.agents/DESIGN.md`, unless client branding applies), and no raw HTML, cramped cards, or rainbow tints.

## Channel packs & primitives

Load [examples](references/examples.md) when switching channels, and never copy one channel's habits onto another (no exec tables on short emails, no **Executive summary** ahead of story decks needing setup first, no forced **Technical details** tables on READMEs, and no Page 1 disclaimers).

## Align & pre-send gate

- **Align silently, challenge blind spots**: Resolve reader, takeaway, register, and medium upfront, asking when ambiguous and proactively challenging when the audience may need a concept or metric explainer.
- **Offer framing options**: Default large docs or decks to **Working Draft** (`DRAFT` marker) and share a short inline outline when framing is open, reserving [calibrate](references/calibrate.md) for explicit style-calibration rounds.
- **10-second check & lint**: Confirm a cold reader grasps stakes, unfamiliar terms, and ask fast with zero prompt leaks, running plain `vale` on substantive docs and drafts so global `~/.config/vale/.vale.ini` merges with any local `.vale.ini` (local taking priority), skipping short chat or PR replies.
- **Vale ignore scope**: `~/.config/vale/.vale.ini` skips local `.agents/` scratch folders, so `cd` into a calibration folder or pass `--ext=.<ext> < <file>`.
- **Review externally when earned**: Run `fmind-review-human` (and `fmind-review-visuals` on visuals) only on explicit review asks or final external/public publish gates per [subagent](../subagent/SKILL.md) Tier 0, verifying links, `@handles`, and previews.

```bash
vale --output=JSON <draft.md>
```

## Task guides

<!-- guides:start -->

- [calibrate](references/calibrate.md): Calibrate voice, layout, and tone with slice variants, edit diffs, and promote lessons.
- [examples](references/examples.md): Imitate prompt-leak replacements, visual channel primitives, and channel example packs (chat, email, PRs, docs).

<!-- guides:end -->

## Documentation

- [write](../write/SKILL.md)
- [docs/repository](../docs/references/repository.md)
- [subagent](../subagent/SKILL.md)
