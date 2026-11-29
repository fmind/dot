---
name: humanize
description: "Write or simplify non-code prose for colleagues, leaders, email, chat, briefs, docs, PRs, and slides with calm formatting (Vale)."
license: MIT
metadata:
  kind: task
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/humanize
  created: "2026-08-20"
  updated: "2026-11-29"
---

# Humanize

Single source of truth for human-facing voice, simplicity, and visual restraint. **Default reader:** a busy colleague or leader wanting business impact, trade-off, and next step in plain prose. **Simple and pleasant by default; depth is opt-in.** Apply principles and granular [examples](references/examples.md), never rigid templates.

## Align First & Offer Variants

Before drafting a big deliverable or sensitive message, ask 2 to 4 brief questions when unclear: what readers already know, exact decision sought, provable facts vs estimates to measure, and language/register (`tu`/`vous` in French). If tone or framing is uncertain, offer 2 to 3 short slice variants or [calibrate](../calibrate/SKILL.md) first.

## Core Rules

1. **Match language and lead with impact**: use the conversation language (keep `tu`/`vous` in French). Open with business impact ("so what") and a human name (`(Log4Shell)`) before raw IDs or mechanics; explain unfamiliar concepts first and pair risks with safeguards.
1. **Select, never dump, and prove every metric**: pick 2 to 3 key points and 1 to 3 baseline-anchored numbers with bold scan leads. Never invent unprovable metrics, even `[DRAFT]`; use Today/After contrast cards, qualitative tables, or a bounded pilot measurement plan instead.
1. **Keep pages airy and authentic**: use 1 to 2 sentence paragraphs (`<= 45` words, sentences `<= 30` words) with blank lines, sentence breaks inside multi-sentence cards (switch to tables at `5+` items), and 1 to 2 `~/.agents/DESIGN.md` accents. Avoid prose walls, `<= 9pt` cards, emojis (anywhere, including Chat), em dashes, middot strips, AI clichés, fake emotional warmth, and prompt/tool/variant leaks ([leak table](references/examples.md#out-of-place-and-prompt-leak-examples-all-surfaces)).
1. **Separate technical detail selectively**: keep non-dev stakeholder prose free of inline backticks (reserve monospace in technical docs for literal commands, flags, or paths); move flags, paths, or raw IDs into a bottom **Technical details** table only when multi-field scanning helps (skip forced README tables, 3-fact emails, and exec dashboard tables).
1. **Link people to real sources**: close executive briefs with live-verified external sources (advisories, standards, CERTs) and put public context in slide speaker notes. In peer threads and PR reviews, link clickable human names to code, tools, or docs rather than bare `path:line`, bare URLs, or `"here"` anchors; never invent URLs.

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

1. **Lint**: `vale --no-global --config ~/.config/vale/.vale.ini --output=JSON <draft.md>` (omit `--config` only when a repo `.vale.ini` loads `Fmind`; use stdin `--ext=.html`/`.md` inside `.agents/`).
1. **Review and inspect**: run `fmind-review-human` (plus `fmind-review-visuals` on rendered assets per [subagent](../subagent/SKILL.md)) and inspect exported PNGs/PDFs directly.

## Documentation

- [Vale](https://docs.vale.sh/), [DESIGN.md](https://github.com/fmind/theme/blob/main/DESIGN.md), [WCAG 2.2](https://www.w3.org/WAI/WCAG22/quickref/)
- Companions: [calibrate](../calibrate/SKILL.md), [draft](../draft/SKILL.md), [write](../write/SKILL.md), [docs](../docs/SKILL.md), [proposal](../proposal/SKILL.md), [diagrams-as-code](../diagrams-as-code/SKILL.md), [trim](../skillify/references/trim.md), [subagent](../subagent/SKILL.md).
