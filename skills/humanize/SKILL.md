---
name: humanize
description: "Write/simplify non-code prose for colleagues, leaders, email, chat, briefs, docs, PRs, slides (Vale)."
---

# Humanize

Human-facing voice, clarity, and restraint across chat, email, PRs, notes, briefs, docs, proposals, slides, sheets, and public posts.

Keep prose simple by default with opt-in depth; treat these rules and [examples](references/examples.md) as principles, not rigid templates.

## Core Principles

### Reader and voice

- **Start from the reader**: Match language and register (`tu` or `vous` in French), open with impact and ask, name concepts (`Log4Shell`) before IDs, and drop internal fields, workflow states, flags, or unrelated repos the reader does not own.
- **Synthesize insight**: State what findings mean, what changes, and what to do next in 2 to 3 points instead of narrating your trail.
- **Use a calm voice**: Write plain words, active verbs, and varied rhythm; skip bullets on a simple thought and preserve the author's voice.
- **Avoid AI tells**: Own uncertainty cleanly; avoid emojis, em dashes, middot strips, AI clichés, and tool leaks ([leaks](references/examples.md#out-of-place-and-prompt-leak-examples-all-surfaces)).

### Proof, layout, and sourcing

- **Anchor claims**: Never invent metrics, dates, or commitments; use placeholders (`[TARGET]`, `[DATE - TBC]`, `[$ TBC]`).
- **Protect boundaries**: Pair risks with safeguards and strip private context externally.
- **Layer depth**: Keep main copy free of raw telemetry and prose backticks (monospace for literal commands, flags, or paths only); move detail to a thread, annex, or **Technical details** table.
- **Keep layout airy**: Use short titles, 1-2 sentence paragraphs, bold leads, and clean tables over card walls (`~/.agents/DESIGN.md`) without compressing clarity.
- **Link by human name**: Link products, repos, code, docs, and advisories on first mention (no bare `path:line`, raw URLs, or `"here"`); place sources in closing sections, `Sources` tabs, or speaker notes.

## Channel Packs & Templates

### Active pack

Load only the active pack ([examples](references/examples.md), [primitives](references/primitives.md), [report.md](templates/report.md), [report.html](templates/report.html)):

- **Chat, email, and posts**: [messages](references/examples/messages.md)
- **Teammates and PRs**: [collaboration](references/examples/collaboration.md)
- **Docs and READMEs**: [docs](references/examples/docs.md)
- **Slides and drafts**: [slides](references/examples/slides.md) ([draft](../draft/SKILL.md) before [write](../write/SKILL.md))
- **Sheets**: [sheets](references/examples/sheets.md)

### Channel boundaries

- Never copy one channel's habits onto another (exec tables on emails, Executive Summaries on story decks, or Page 1 disclaimers).
- Report cuts in chat, never inside the deliverable.

## Align First & Offer Variants

- **Every message**: Resolve reader, takeaway, and exclusions silently when clear; ask first only when ambiguous.
- **Verify ownership and medium**: Confirm deliverable ownership before creating a Doc or Deck, and pick a chat update or lean Sheet when lighter.
- **Working drafts**: Default new big deliverables to **Working Draft** unless formal delivery is asked.
- **Outlines and variants**: Share a short outline (mode, structure, scope, exclusions), separate facts from estimates, and offer 3+ variants via [calibrate](../calibrate/SKILL.md) when framing is open.

## Pre-Send Gate

### Review and lint

- **10-second check**: Confirm a cold reader grasps the verdict and ask in 10 seconds, detail is layered, and tone stays calm.
- **Mechanical lint**: Run Vale on high-stakes or public copy (`MiddotStrip`: `SKILL.md`, `GUIDE.md`, `.html`, `.typ`; omit `--config` inside repos with `Fmind`), skipping short replies.
- **Editorial review**: Run `fmind-review-human` (and `fmind-review-visuals` on rendered assets) when asked or crossing an external boundary ([subagent](../subagent/SKILL.md)), inspecting exported PNGs or PDFs directly.
- **Public pre-flight**: Verify `@handles`, credits, rendered previews, and final sign-off before posting.

```bash
vale --no-global --config ~/.config/vale/.vale.ini --output=JSON <draft.md>
```

## Documentation

- [Vale](https://docs.vale.sh/)
- [Google Developer Documentation Style Guide](https://developers.google.com/style)
- [DESIGN.md](https://github.com/fmind/theme/blob/main/DESIGN.md)
- [WCAG 2.2](https://www.w3.org/WAI/WCAG22/quickref/)
- Companion skills: [calibrate](../calibrate/SKILL.md), [draft](../draft/SKILL.md), [write](../write/SKILL.md), [docs](../docs/SKILL.md), [proposal](../proposal/SKILL.md), [diagrams-as-code](../diagrams-as-code/SKILL.md), [trim](../skillify/references/trim.md), [subagent](../subagent/SKILL.md).
