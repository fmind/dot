---
name: humanize
description: "Write/simplify non-code prose for colleagues, leaders, email, chat, briefs, docs, PRs, slides (Vale)."
---

# Humanize

Human-facing voice, clarity, and restraint across chat, email, PRs, briefs, docs, proposals, slides, sheets, and posts.

Keep prose simple with opt-in depth, treating these rules and [examples](references/examples.md) as principles rather than rigid templates.

## Core principles

### Reader and voice

- **Start from the reader**: Match language and register (`tu` or `vous` in French), open with impact and ask, name concepts (Log4Shell) before IDs, and drop internal fields.
- **Synthesize insight**: State meaning, change, and next step in 2 to 3 points instead of narrating your trail.
- **Use a calm voice**: Write plain words and active verbs, skipping bullets on a simple thought and preserving the author's voice.
- **Avoid AI tells**: Own uncertainty cleanly and drop emojis, em dashes, middot strips, clichés, and tool leaks per [leaks](references/examples.md#out-of-place-and-prompt-leak-examples-all-surfaces).

### Proof, layout, and sourcing

- **Anchor claims**: Never invent metrics, dates, or commitments, using placeholders (`[TARGET]`, `[DATE - TBC]`, `[$ TBC]`).
- **Protect boundaries**: Pair risks with safeguards and strip private context externally.
- **Layer depth**: Use **bold** for apps or services, _italics_ for UI labels, roles, or plans, plain text for short IDs, and backticks strictly for source code, literal commands, flags, or paths, moving telemetry to a thread, annex, or **Technical details** table.
- **Keep layout airy**: Use short titles, 1 to 2 sentence paragraphs, bold leads, and clean tables (`~/.agents/DESIGN.md`).
- **Link by human name**: Link sources on first mention (no bare `path:line`, raw URLs, or `"here"`), placing references in closing sections, `Sources` tabs, or speaker notes.

## Channel packs & templates

### Active pack

Load only the active pack plus [examples](references/examples.md), [primitives](references/primitives.md), or [report.md](templates/report.md):

- **Chat, email, and posts**: [messages](references/examples/messages.md)
- **Teammates and PRs**: [collaboration](references/examples/collaboration.md)
- **Docs and READMEs**: [docs](references/examples/docs.md)
- **Slides and drafts**: [slides](references/examples/slides.md) ([draft](../draft/SKILL.md) before [write](../write/SKILL.md))
- **Sheets**: [sheets](references/examples/sheets.md)

### Channel boundaries

- Never copy one channel's habits onto another (exec tables on emails, Executive Summaries on story decks, or Page 1 disclaimers).
- Report cuts in chat, never inside the deliverable.

## Align first & offer variants

- **Every message**: Resolve reader, takeaway, and exclusions silently when clear, asking first only when ambiguous.
- **Ownership and medium**: Confirm deliverable ownership before creating a Doc or Deck, picking chat or a lean Sheet when lighter.
- **Working drafts**: Default new big deliverables to **Working Draft** unless formal delivery is asked.
- **Outlines and variants**: Share a short outline, separate facts from estimates, and offer 3+ variants via [calibrate](../calibrate/SKILL.md) when framing is open.

## Pre-send gate

### Review and lint

- **10-second check**: Confirm a cold reader grasps the verdict and ask in 10 seconds with layered detail and calm tone.
- **Mechanical lint**: Run Vale on high-stakes copy (`SKILL.md`, `GUIDE.md`, `.md`, `.mdx`, `.txt`, `.html`, `.htm`, `.typ`), omitting `--config` only when a root `.vale.ini` loads `Fmind`.
- **Rule severities**: `Fmind.MiddotStrip`, `Fmind.ProseSemicolon`, and `Fmind.NestedParens` error on non-template `skills/**/*.md`, `.agents/skills/**/*.md`, and `**/{SKILL,GUIDE}.md`. On general `.md` prose, `Fmind.ProseSemicolon` and `Fmind.NestedParens` warn and `Fmind.MiddotStrip` stays disabled (only `Fmind.MiddotStrip` warns on `.html`, `.htm`, and `.typ`).
- **Editorial review**: Run `fmind-review-human` (and `fmind-review-visuals` on visuals) when asked or at external boundaries per [subagent](../subagent/SKILL.md), inspecting exported renders directly.
- **Public pre-flight**: Verify `@handles`, credits, previews, and final sign-off before posting.

```bash
vale --no-global --config ~/.config/vale/.vale.ini --output=JSON <draft.md>
```

## Documentation

- [Vale](https://docs.vale.sh/)
- [Google style guide](https://developers.google.com/style)
- [DESIGN.md](https://github.com/fmind/theme/blob/main/DESIGN.md)
- [WCAG 2.2](https://www.w3.org/WAI/WCAG22/quickref/)
- [calibrate](../calibrate/SKILL.md)
- [draft](../draft/SKILL.md)
- [write](../write/SKILL.md)
- [docs](../docs/SKILL.md)
- [proposal](../proposal/SKILL.md)
- [diagrams-as-code](../diagrams-as-code/SKILL.md)
- [trim](../skillify/references/trim.md)
- [subagent](../subagent/SKILL.md)
