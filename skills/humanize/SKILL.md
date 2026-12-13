---
name: humanize
description: "Write/simplify non-code prose for colleagues, leaders, email, chat, briefs, docs, PRs, slides (Vale)."
---

# Humanize

Human-facing voice, clarity, and restraint across chat, email, PRs, notes, briefs, docs, proposals, slides, sheets, and public posts. **Simple by default. Depth is opt-in.** Treat these rules and [examples](references/examples.md) as principles, not rigid templates.

## Core Principles

- **Start from the reader**: Match language and register (`tu` or `vous` in French). Open with impact and ask, name human concepts (`Log4Shell`) before IDs, and teach unfamiliar ideas concept-first.
- **Synthesize insight**: Never narrate your investigation trail. State what findings mean, what changes, and what to do next in 2 to 3 points.
- **Use a calm, human voice**: Write plain words, active verbs, and varied rhythm. Skip bullets on a simple thought, own uncertainty cleanly, preserve the author's voice when editing, and avoid emojis, em dashes, middot strips, AI clichés, and tool leaks ([leaks](references/examples.md#out-of-place-and-prompt-leak-examples-all-surfaces)).
- **Prove claims and protect boundaries**: Anchor numbers to real baselines and never invent metrics, dates, or commitments. Use placeholders (`[TARGET]`, `[DATE - TBC]`, `[$ TBC]`) in drafts, pair risks with safeguards, and strip private context on external surfaces.
- **Layer depth progressively**: Keep the main message free of raw telemetry and prose backticks (reserve monospace for literal commands, flags, or paths). Move detail to a thread, linked doc, annex, or bottom **Technical details** table.
- **Keep layout airy**: Use short titles, 1 to 2 sentence paragraphs with blank lines, bold scan leads, and clean tables over card walls (`~/.agents/DESIGN.md`). Never compress clarity into shorthand.
- **Link sources by human name**: Link products, repos, code, docs, and advisories on first mention instead of bare `path:line`, raw URLs, or `"here"`. Put source lists in closing sections, `Sources` tabs, or speaker notes.

## Channel Packs & Templates

Load only the active pack ([examples](references/examples.md), [primitives](references/primitives.md), [report.md](templates/report.md), [report.html](templates/report.html)):

- **Chat, email, and posts**: [messages](references/examples/messages.md)
- **Teammates and PRs**: [collaboration](references/examples/collaboration.md)
- **Docs and READMEs**: [docs](references/examples/docs.md)
- **Slides and drafts**: [slides](references/examples/slides.md) ([draft](../draft/SKILL.md) before [write](../write/SKILL.md))
- **Sheets**: [sheets](references/examples/sheets.md)

Never copy one channel's habits onto another (exec tech tables on emails, Executive Summaries on story decks, or Page 1 disclaimer boxes). Report cuts in chat, never inside the deliverable.

## Align First & Offer Variants

- **Every message**: Resolve reader, takeaway, and exclusions silently when clear, and ask first only when ambiguous.
- **Big deliverables**: Default new docs to **Working Draft** unless formal delivery is asked. Share a short outline (mode, structure, scope, exclusions), separate facts from estimates, and offer 3+ slice variants via [calibrate](../calibrate/SKILL.md) when framing is open.

## Pre-Send Gate

- **10-second check**: Confirm a cold reader can grasp the verdict and ask in 10 seconds, the investigation trail is layered out, and the tone reads like a calm peer.
- **Mechanical lint (long-form, public, high-stakes)**: Run Vale on long-form, public, or high-stakes copy (`Fmind.MiddotStrip` flags prose middot strips, and omit `--config` when a repo `.vale.ini` already loads `Fmind`). Skip Vale on short 1:1 replies.
- **Editorial review and public pre-flight**: Invoke `fmind-review-human` (plus `fmind-review-visuals` on rendered assets) when asked or crossing an external-publish boundary ([subagent](../subagent/SKILL.md)), and inspect exported PNGs or PDFs directly. Before any public post, verify `@handles`, credits, and rendered previews, and confirm final sign-off.

```bash
vale --no-global --config ~/.config/vale/.vale.ini --output=JSON <draft.md>
```

## Documentation

- [Vale](https://docs.vale.sh/)
- [Google Developer Documentation Style Guide](https://developers.google.com/style)
- [DESIGN.md](https://github.com/fmind/theme/blob/main/DESIGN.md)
- [WCAG 2.2](https://www.w3.org/WAI/WCAG22/quickref/)
- Companion skills: [calibrate](../calibrate/SKILL.md), [draft](../draft/SKILL.md), [write](../write/SKILL.md), [docs](../docs/SKILL.md), [proposal](../proposal/SKILL.md), [diagrams-as-code](../diagrams-as-code/SKILL.md), [trim](../skillify/references/trim.md), [subagent](../subagent/SKILL.md).
