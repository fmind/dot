---
name: humanize
description: "Write/simplify non-code prose for colleagues, leaders, email, chat, briefs, docs, PRs, slides (Vale)."
---

# Humanize

Human-facing voice, clarity, and restraint across chat, email, PRs, notes, briefs, docs, proposals, slides, sheets, and public posts.

Keep prose simple by default with opt-in depth, treating these rules and [examples](references/examples.md) as principles rather than rigid templates.

## Core Principles

### Reader and voice

- **Start from the reader**: Match language and register (`tu` or `vous` in French), open with impact and ask, name concepts (`Log4Shell`) before IDs, and teach unfamiliar ideas concept-first.
- **Synthesize insight**: State what findings mean, what changes, and what to do next in 2 to 3 points instead of narrating your trail.
- **Use a calm voice**: Write plain words, active verbs, and varied rhythm while skipping bullets on a simple thought and preserving the author's voice.
- **Avoid AI tells**: Own uncertainty cleanly and avoid emojis, em dashes, middot strips, AI clichés, and tool leaks ([leaks](references/examples.md#out-of-place-and-prompt-leak-examples-all-surfaces)).

### Proof, layout, and sourcing

- **Anchor claims**: Never invent metrics, dates, or commitments, and use placeholders (`[TARGET]`, `[DATE - TBC]`, `[$ TBC]`) in drafts.
- **Protect boundaries**: Pair risks with safeguards and strip private context on external surfaces.
- **Layer depth**: Keep main copy free of raw telemetry and prose backticks (monospace for literal commands, flags, or paths only), moving detail to a thread, annex, or bottom **Technical details** table.
- **Keep layout airy**: Use short titles, 1 to 2 sentence paragraphs, bold scan leads, and clean tables over card walls (`~/.agents/DESIGN.md`) without compressing clarity into shorthand.
- **Link by human name**: Link products, repos, code, docs, and advisories on first mention instead of bare `path:line`, raw URLs, or `"here"`, placing source lists in closing sections, `Sources` tabs, or speaker notes.

## Channel Packs & Templates

### Active pack

Load only the active pack ([examples](references/examples.md), [primitives](references/primitives.md), [report.md](templates/report.md), [report.html](templates/report.html)):

- **Chat, email, and posts**: [messages](references/examples/messages.md)
- **Teammates and PRs**: [collaboration](references/examples/collaboration.md)
- **Docs and READMEs**: [docs](references/examples/docs.md)
- **Slides and drafts**: [slides](references/examples/slides.md) ([draft](../draft/SKILL.md) before [write](../write/SKILL.md))
- **Sheets**: [sheets](references/examples/sheets.md)

### Channel boundaries

- Never copy one channel's habits onto another (exec tech tables on emails, Executive Summaries on story decks, or Page 1 disclaimer boxes).
- Report cuts in chat, never inside the deliverable.

## Align First & Offer Variants

- **Every message**: Resolve reader, takeaway, and exclusions silently when clear, and ask first only when ambiguous.
- **Working drafts**: Default new big deliverables to **Working Draft** unless formal delivery is asked.
- **Outlines and variants**: Share a short outline (mode, structure, scope, exclusions), separate facts from estimates, and offer 3+ slice variants via [calibrate](../calibrate/SKILL.md) when framing is open.

## Pre-Send Gate

### Review and lint

- **10-second check**: Confirm a cold reader grasps the verdict and ask in 10 seconds, the trail is layered out, and the tone reads like a calm peer.
- **Mechanical lint**: Run Vale on long-form, public, or high-stakes copy (`Fmind.MiddotStrip` flags middot strips; omit `--config` when a repo `.vale.ini` loads `Fmind`) and skip it on short 1:1 replies.
- **Editorial review**: Invoke `fmind-review-human` (plus `fmind-review-visuals` on rendered assets) when asked or crossing an external-publish boundary ([subagent](../subagent/SKILL.md)), inspecting exported PNGs or PDFs directly.
- **Public pre-flight**: Verify `@handles`, credits, and rendered previews, and confirm final sign-off before any public post.

```bash
vale --no-global --config ~/.config/vale/.vale.ini --output=JSON <draft.md>
```

## Documentation

- [Vale](https://docs.vale.sh/)
- [Google Developer Documentation Style Guide](https://developers.google.com/style)
- [DESIGN.md](https://github.com/fmind/theme/blob/main/DESIGN.md)
- [WCAG 2.2](https://www.w3.org/WAI/WCAG22/quickref/)
- Companion skills: [calibrate](../calibrate/SKILL.md), [draft](../draft/SKILL.md), [write](../write/SKILL.md), [docs](../docs/SKILL.md), [proposal](../proposal/SKILL.md), [diagrams-as-code](../diagrams-as-code/SKILL.md), [trim](../skillify/references/trim.md), [subagent](../subagent/SKILL.md).
