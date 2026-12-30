---
name: humanize
description: "Write, simplify, or calibrate non-code prose with slice variants and edit diffs across email, chat, briefs, docs, PRs, and slides (Vale)."
---

# Humanize

Human-facing voice, clarity, and restraint across chat, email, PRs, briefs, docs, proposals, slides, sheets, and posts.

Use these rules and [examples](references/examples/GUIDE.md) as principles, not rigid templates.

## Core principles

### Reader and voice

- **Start from the reader**: Match language and register (`tu` or `vous`), open with impact and ask, name concepts before IDs, and drop internal fields.
- **Synthesize insight**: State meaning, change, and next step in 2 to 3 points instead of narrating your trail.
- **Use a calm voice**: Write plain words and active verbs, skipping bullets on simple thoughts and avoiding AI tells per [examples](references/examples/GUIDE.md#out-of-place-and-prompt-leak-examples-all-surfaces).
- **French typography**: In French prose, use a non-breaking space (`&nbsp;` in HTML, `\u00A0` in text) before `?`, `!`, `:`, `;`, and `€`.
- **French units**: Also use a non-breaking space between numbers and units (`jours`, `mois`, `ans`, `min`).

### Proof, layout, and sourcing

- **Anchor claims**: Mark missing metrics or dates with placeholders (`[TARGET]`, `[DATE - TBC]`) and pair risks with safeguards.
- **Keep layout airy**: Use short titles, 1 to 2 sentence paragraphs, bold leads, supported semantics (`~/.agents/DESIGN.md`), and no raw HTML or rainbow tints.
- **Link both ways**: Link internal sections and external claims by human name, closing docs with **Sources** and keeping telemetry in **Technical details**.

## Channel packs & primitives

Load [examples](references/examples/GUIDE.md) and [primitives](references/primitives.md) when switching channels, and never copy one channel's habits onto another.

## Task guides

<!-- guides:start -->

- [calibrate](references/calibrate.md): Calibrate voice, layout, and tone with slice variants, edit diffs, and promote lessons.
- [examples](references/examples/GUIDE.md): Prompt-leak replacements and channel example packs (chat, email, PRs, docs).

<!-- guides:end -->

## Align & Pre-send gate

- **Align silently when clear**: Resolve reader, takeaway, and medium upfront, asking only when ambiguous, and default large docs to **Working Draft**.
- **Offer variants**: Share an outline and 3+ variants via [calibrate](references/calibrate.md) when framing is open.
- **10-second check & lint**: Confirm a cold reader grasps verdict and ask fast, then run Vale (repo-root `.vale.ini`, or `~/.config/vale/.vale.ini` for drafts).
- **Vale ignore scope**: `~/.config/vale/.vale.ini` skips local `.agents/` scratch folders, so `cd` into a calibration folder or pass `--ext=.<ext> < <file>`.
- **Review externally**: Run `fmind-review-human` (and `fmind-review-visuals` on visuals) per [subagent](../subagent/SKILL.md), verifying `@handles` and previews.

```bash
vale --no-global --config ~/.config/vale/.vale.ini --output=JSON <draft.md>
```

## Documentation

- [write](../write/SKILL.md)
- [docs/repository](../docs/references/repository/GUIDE.md)
- [subagent](../subagent/SKILL.md)
