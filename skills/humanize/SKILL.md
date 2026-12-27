---
name: humanize
description: "Write, simplify, or calibrate non-code prose with slice variants and edit diffs across email, chat, briefs, docs, PRs, and slides (Vale)."
---

# Humanize

Human-facing voice, clarity, and restraint across chat, email, PRs, briefs, docs, proposals, slides, sheets, and posts.

Keep prose clear and simple with opt-in depth, using these rules and [examples](references/examples.md) as principles, not rigid templates.

## Core principles

### Reader and voice

- **Start from the reader**: Match language and register (`tu` or `vous` in French), open with impact and ask, name concepts (Log4Shell) before IDs, and drop internal fields.
- **Synthesize insight**: State meaning, change, and next step in 2 to 3 points instead of narrating your trail.
- **Use a calm voice**: Write plain words and active verbs, skipping bullets on a simple thought and preserving the author's voice.
- **Avoid AI tells**: Own uncertainty cleanly and drop emojis, em dashes, middot strips, clichés, and tool leaks per [leaks](references/examples.md#out-of-place-and-prompt-leak-examples-all-surfaces).

### Proof, layout, and sourcing

- **Anchor claims**: Never invent metrics, dates, or commitments, using placeholders (`[TARGET]`, `[DATE - TBC]`, `[$ TBC]`).
- **Protect boundaries**: Pair risks with safeguards and strip private context externally.
- **Use visual features**: Apply supported **bold**, _italics_, semantic color (`~/.agents/DESIGN.md`), callouts, pills, tables, and diagrams to aid scanning.
- **Link both ways**: Link internal files/sections and external claims, sources or solutions by human name on first mention, plus closing **Sources**, tabs, or footnotes.
- **Keep emphasis clean**: Use backticks for code/commands/flags/paths, plain text for IDs, restrained color (no rainbows or raw HTML), and move telemetry to **Technical details**.
- **Keep layout airy**: Use short titles, 1 to 2 sentence paragraphs, and bold leads (`~/.agents/DESIGN.md`).

## Channel packs & templates

Load only the active guide with [examples](references/examples.md), [primitives](references/primitives.md), or [report.md](templates/report.md) (`write/draft` before `write` for slides).

- Never copy one channel's habits onto another (exec tables on emails, Executive Summaries on story decks, or Page 1 disclaimers).
- Report cuts in chat, never inside the deliverable.

## Task guides

<!-- guides:start -->

- [calibrate](references/calibrate/GUIDE.md): Calibrate voice, layout, and tone with slice variants, edit diffs, and promote lessons.
- [collaboration](references/examples/collaboration.md): Teammate updates, humble pushback, and GitHub PR prose examples.
- [docs](references/examples/docs.md): Document, executive brief, ADR, and README layout and voice examples.
- [messages](references/examples/messages.md): Chat message, email, and status update prose examples.
- [sheets](references/examples/sheets.md): Multi-tab executive and operational Google Sheets presentation examples.
- [slides](references/examples/slides.md): 16:9 Google Slides story deck and visual layout examples.

<!-- guides:end -->

## Align first & offer variants

- **Every message**: Resolve reader, takeaway, and exclusions silently when clear, asking first only when ambiguous.
- **Ownership and medium**: Confirm deliverable ownership before creating a Doc or Deck, picking chat or a lean Sheet when lighter.
- **Working drafts**: Default new big deliverables to **Working Draft** unless formal delivery is asked.
- **Outlines and variants**: Share a short outline, separate facts from estimates, and offer 3+ variants via [calibrate](references/calibrate/GUIDE.md) when framing is open.

## Pre-send gate

### Review and lint

- **10-second check**: Confirm a cold reader grasps the verdict and ask in 10 seconds with layered detail and calm tone.
- **Mechanical lint**: Run Vale on the draft using `~/.config/vale/.vale.ini` (omit `--config` only when a root `.vale.ini` loads `Fmind`).
- **Editorial review**: Run `fmind-review-human` (plus `fmind-review-visuals` on visuals) at external boundaries per [subagent](../subagent/SKILL.md), inspecting renders directly.
- **Public pre-flight**: Verify `@handles`, credits, previews, and final sign-off before posting.

```bash
vale --no-global --config ~/.config/vale/.vale.ini --output=JSON <draft.md>
```

## Documentation

- [Vale](https://docs.vale.sh/)
- [Google style guide](https://developers.google.com/style)
- [DESIGN.md](https://github.com/fmind/theme/blob/main/DESIGN.md)
- [WCAG 2.2](https://www.w3.org/WAI/WCAG22/quickref/)
- [No AI Slop: A Manifesto](https://gist.github.com/dexhorthy/4cc96f01be5b1208519e75dad250a948)
