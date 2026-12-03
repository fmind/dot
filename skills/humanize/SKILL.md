---
name: humanize
description: "Write or simplify non-code prose for colleagues, leaders, email, chat, briefs, docs, PRs, and slides with calm formatting (Vale)."
license: MIT
metadata:
  kind: task
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/humanize
  created: "2026-08-20"
  updated: "2026-12-02"
---

# Humanize

Single source of truth for human-facing voice and visual restraint. **Default reader:** a busy colleague or leader wanting impact, trade-off, and next step in plain prose. **Simple by default; depth is opt-in.** Treat rules and [examples](references/examples.md) as taste guidance, never rigid templates: use critical thinking and adapt to the topic, reader, and decision.

## Align First & Offer Variants

Default new docs to a light **Working Draft** unless formal or external delivery is requested. Before generating any Google Doc, Sheet, or Deck, share a 10-line outline (mode, sections/tabs/columns, length cap, and out-of-scope items) and confirm what readers know, exact decision sought, provable facts vs estimates, and language/register (`tu`/`vous` in French). If tone or framing is uncertain, offer 2 to 3 short slice variants or [calibrate](../calibrate/SKILL.md) first.

## Core Rules

1. **Match language and lead with impact**: use the target room, thread, or conversation language (keep `tu`/`vous` in French). Open with business impact ("so what") and a human name (`(Log4Shell)`) before raw IDs or mechanics; explain unfamiliar concepts first and pair risks with safeguards.
1. **Select, prove, and challenge**: run a mandatory **audience filter** before writing so every fact matches what the recipient cares about (drop telemetry, version matrices, hardware flags, or internal plumbing for leaders). Pick 2 to 3 key points and 1 to 3 verified numbers with bold scan leads; never invent metrics or unapproved deadlines (use explicit placeholders like `[TARGET]`, `[DATE - TBC]`, `[$ TBC]` in drafts; suggest update times in chat). Act as an insightful peer: proactively surface trade-offs, blind spots, and ideas rather than passively summarizing notes.
1. **Keep pages airy and clear**: use short natural titles and never squeeze clarity into terse shorthand to chase 1 page. Use 1 to 2 sentence paragraphs (`<= 45`w, sentences `<= 30`w) with blank lines, sentence breaks inside multi-sentence cards (tables at `5+` items), and 1 to 2 `~/.agents/DESIGN.md` accents. Avoid prose walls, `<= 9pt` cards, emojis, em dashes, middot strips, AI clichés, fake warmth, and prompt/tool/variant leaks ([leak table](references/examples.md#out-of-place-and-prompt-leak-examples-all-surfaces)).
1. **Separate technical detail selectively**: keep stakeholder prose free of inline backticks (use monospace only for literal commands, flags, or paths in technical docs). Put flags, paths, or raw IDs in a bottom **Technical details** table only when multi-field scanning helps (skip on executive emails, forced README tables, and short reminders).
1. **Link real sources**: add `Sources` by medium (`Sources` tab on multi-tab `.gdoc`/Sheets, closing `Sources` section on short briefs, speaker notes on slides). Link products, repos, consoles, and advisories on first mention using human names (never bare URLs, `"here"`, or guessed URLs), with muted `(source: [Label](url))` on unlinked claims.

## Channel Examples & Primitives

Load only the active pack ([reader lenses & leak index](references/examples.md), [channel primitives](references/primitives.md), [report.md](templates/report.md), [report.html](templates/report.html)):

- **Chat, emails, status**: [messages](references/examples/messages.md) (EN/FR Chat `~50` to `80`w + thread; Email `~120` to `160`w, polite neutral French, selective `<hr>`).
- **Pushback & PRs**: [collaboration](references/examples/collaboration.md) (`"Let's not..."` Chat pushback, humble question-led PR reviews with links + snippets, zero `Nit:`).
- **Docs, ADRs, READMEs**: [docs](references/examples/docs.md) (titled 2-paragraph summary, impact first, card sentence breaks, Quickstart-first READMEs).
- **Slides & drafts**: [slides](references/examples/slides.md) (`~35` to `75`w live, `~50` to `95`w async; concept-first arc; [draft](../draft/SKILL.md) before [write](../write/SKILL.md)).
- **Sheets**: [sheets](references/examples/sheets.md) (1-page `Overview`, 3 KPI cards, single-hue color scales, `$`/`€`, native Tables, `Sources` tab).

On tight rewrites, state cuts outside the text. Never force one channel's pattern onto another (for example, `<hr>` tables on 3-fact reminders, Executive Summaries on story decks, or Page 1 synthetic disclaimer boxes).

## Pre-Send Gate

Apply to long-form, public, or high-stakes deliverables; skip Vale and subagents on short 1:1 replies or chat unless asked.

1. **Lint (mechanical only)**: `vale --no-global --config ~/.config/vale/.vale.ini --output=JSON <draft.md>` (omit `--config` only when a repo `.vale.ini` loads `Fmind`; use stdin `--ext=.html`/`.md` inside `.agents/`). Keep Vale strictly on mechanical checks (em dashes, emojis, middot strips); never overfit with word or sentence blacklists.
1. **Review and inspect**: run `fmind-review-human` (plus `fmind-review-visuals` on rendered assets per [subagent](../subagent/SKILL.md)) and inspect exported PNGs/PDFs directly.

## Documentation

- [Vale](https://docs.vale.sh/), [DESIGN.md](https://github.com/fmind/theme/blob/main/DESIGN.md), [WCAG 2.2](https://www.w3.org/WAI/WCAG22/quickref/)
- Companions: [calibrate](../calibrate/SKILL.md), [draft](../draft/SKILL.md), [write](../write/SKILL.md), [docs](../docs/SKILL.md), [proposal](../proposal/SKILL.md), [diagrams-as-code](../diagrams-as-code/SKILL.md), [trim](../skillify/references/trim.md), [subagent](../subagent/SKILL.md).
