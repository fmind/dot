---
name: humanize
description: "Write/simplify non-code prose for colleagues, leaders, email, chat, briefs, docs, PRs, slides (Vale)."
license: MIT
metadata:
  kind: task
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/humanize
  created: "2026-08-20"
  updated: "2026-12-06"
---

# Humanize

Human-facing voice, clarity, and restraint across every format (chat, email, PRs, notes, briefs, docs, proposals, slides, sheets, and public posts).

**Simple by default. Depth is opt-in.** Treat these rules and [examples](references/examples.md) as principles, never rigid templates.

## Core Principles

1. **Start from the reader, not your trail**: Match the room language and register (`tu` or `vous` in French). Open with the impact and ask that matter to the reader, using a human name (`Log4Shell`) before raw IDs or mechanics. Use a concept-first story arc when teaching an unfamiliar idea or pitching adoption.
1. **Synthesize insight and cut the noise**: Never narrate your investigation step by step. Turn raw findings, logs, and work into what they mean, what changes, and what to do next. Keep 2 to 3 key points and drop or demote everything else.
1. **Write in a calm, human voice**: Use plain words, concrete actors, active verbs, and non-defensive framing. Vary sentence rhythm, match structure to message weight (skip bullets on a simple thought), own uncertainty cleanly, and answer every question asked. Avoid emojis, em dashes, middot strips, AI clichés, fake warmth, and prompt or tool leaks ([leaks and clichés](references/examples.md#out-of-place-and-prompt-leak-examples-all-surfaces)). When simplifying an existing draft, preserve the author's voice, intent, and verified facts.
1. **Prove claims and protect audience boundaries**: Anchor numbers to real baselines and never invent metrics, dates, or unapproved commitments. Use explicit placeholders (`[TARGET]`, `[DATE - TBC]`, `[$ TBC]`) in drafts, or honest contrasts and pilot plans when hard numbers do not exist. Pair risks with safeguards, name blind spots openly, and strip internal names or private context before external surfaces.
1. **Layer depth progressively**: Keep the main message free of internal plumbing, raw telemetry, and prose backticks (reserve monospace for literal commands, flags, or paths in technical docs). Put supporting detail in the right secondary layer for the channel: a thread reply, a linked doc, an annex, or a bottom **Technical details** table only when multi-field scanning helps.
1. **Keep layout airy and scannable**: Use short, natural titles, 1 to 2 sentence paragraphs with blank lines, and bold scan leads. Prefer clean tables over cramped card walls, use restrained brand accents (`~/.agents/DESIGN.md`), and never compress clarity into shorthand just to fit one page.
1. **Link real sources by human name**: Link products, repos, code, docs, and advisories on first mention using readable names instead of bare `path:line`, raw URLs, `"here"`, or guessed URLs. Place source lists where the medium expects them (closing section, `Sources` tab, or slide speaker notes).

## Channel Packs & Templates

Load only the active pack ([examples](references/examples.md), [primitives](references/primitives.md), [report.md](templates/report.md), [report.html](templates/report.html)):

- **Chat, email & public posts**: [messages](references/examples/messages.md) (natural EN/FR Chat pings and updates, executive alerts, polite client emails, status updates, public posts).
- **Teammates & PRs**: [collaboration](references/examples/collaboration.md) (investigation takeaways, peer trade-off asks, shared pushback, humble PR reviews, PR descriptions).
- **Docs & READMEs**: [docs](references/examples/docs.md) (executive briefs, lightweight ADRs, concrete Quickstart-first READMEs).
- **Slides & drafts**: [slides](references/examples/slides.md) (concept-first story arcs, honest contrast cards, speaker-note sources, [draft](../draft/SKILL.md) before [write](../write/SKILL.md)).
- **Sheets**: [sheets](references/examples/sheets.md) (executive-to-raw workbook hierarchy, visual cues, and `Sources` tab).

Never copy one channel's habits onto another (such as technical tables on executive emails, Executive Summaries on story decks, or Page 1 synthetic disclaimer boxes). When trimming a draft, tell the user what you cut in chat, never inside the deliverable.

## Align First & Offer Variants

- **Every message**: Resolve the reader, the single takeaway or decision, and what to leave out silently when clear; ask first only when ambiguous. When tightening an existing draft, keep the author's meaning intact and report substantive cuts in chat.
- **Big deliverables (Docs, Sheets, Decks, Proposals)**: Default new docs to **Working Draft** unless formal delivery is requested. Share a short outline first (mode, structure, scope, exclusions) and confirm reader, decision, verified facts vs. estimates, and register. When framing is open, offer 3+ slice variants via [calibrate](../calibrate/SKILL.md).

## Pre-Send Gate

- **Everyday 10-second check (all messages)**: Can the reader grasp the verdict and ask in 10 seconds? Do they have enough context to understand this cold? Did I cut or layer out my investigation trail? Does it sound like a calm peer rather than a formatted report?
- **Mechanical lint (long-form, public, or high-stakes work)**: Run `vale --no-global --config ~/.config/vale/.vale.ini --output=JSON <draft.md>` (omit `--config` when repo `.vale.ini` loads `Fmind`). Skip Vale and subagents on short 1:1 replies unless asked.
- **Editorial review and public pre-flight**: Run `fmind-review-human` (plus `fmind-review-visuals` on rendered assets per [subagent](../subagent/SKILL.md)) and inspect exported PNGs or PDFs directly. Before any irreversible public post (social, newsletter, public issue), verify exact `@handles` and tags, co-author or partner credits, and rendered link or media previews, and confirm final sign-off.

## Documentation

- [Vale](https://docs.vale.sh/), [DESIGN.md](https://github.com/fmind/theme/blob/main/DESIGN.md), [WCAG 2.2](https://www.w3.org/WAI/WCAG22/quickref/)
- Companions: [calibrate](../calibrate/SKILL.md), [draft](../draft/SKILL.md), [write](../write/SKILL.md), [docs](../docs/SKILL.md), [proposal](../proposal/SKILL.md), [diagrams-as-code](../diagrams-as-code/SKILL.md), [trim](../skillify/references/trim.md), [subagent](../subagent/SKILL.md).
