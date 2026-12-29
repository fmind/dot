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

### Proof, layout, and sourcing

- **Anchor claims**: Mark missing metrics or dates with placeholders (`[TARGET]`, `[DATE - TBC]`) and pair risks with safeguards.
- **Keep layout airy**: Use short titles, 1 to 2 sentence paragraphs, bold leads, supported semantics (`~/.agents/DESIGN.md`), and no raw HTML or rainbow tints.
- **Link both ways**: Link internal sections and external claims by human name, closing docs with **Sources** and keeping telemetry in **Technical details**.

## Channel packs & templates

Load only the active pack under [examples](references/examples/GUIDE.md), [primitives](references/primitives.md), or [report.md](templates/report.md) (`write/draft` before `write` for slides). Never copy one channel's habits onto another.

## Task guides

<!-- guides:start -->

- [calibrate](references/calibrate/GUIDE.md): Calibrate voice, layout, and tone with slice variants, edit diffs, and promote lessons.
- [examples](references/examples/GUIDE.md): Reader lenses, prompt-leak replacements, and channel example packs (chat, email, PRs, docs, sheets, slides).

<!-- guides:end -->

## Align & Pre-send gate

- **Align silently when clear**: Resolve reader, takeaway, and medium upfront, asking only when ambiguous, and default large docs to **Working Draft**.
- **Offer variants**: Share an outline and 3+ variants via [calibrate](references/calibrate/GUIDE.md) when framing is open.
- **10-second check & lint**: Confirm a cold reader grasps verdict and ask fast, then run Vale (`~/.config/vale/.vale.ini`, or root `.vale.ini`).
- **Review externally**: Run `fmind-review-human` (and `fmind-review-visuals` on visuals) per [subagent](../subagent/SKILL.md), verifying `@handles` and previews.

```bash
vale --no-global --config ~/.config/vale/.vale.ini --output=JSON <draft.md>
```

## Documentation

- [Vale](https://docs.vale.sh/)
- [Google style guide](https://developers.google.com/style)
- [DESIGN.md](https://github.com/fmind/theme/blob/main/DESIGN.md)
- [WCAG 2.2](https://www.w3.org/WAI/WCAG22/quickref/)
