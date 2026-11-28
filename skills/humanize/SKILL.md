---
name: humanize
description: "Write or simplify non-code prose for colleagues, leaders, email, chat, briefs, docs, PRs, and slides with calm formatting (Vale)."
license: MIT
metadata:
  kind: task
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/humanize
  created: "2026-08-20"
  updated: "2026-11-28"
---

# Humanize

Simplicity guide for human-facing writing. **Default reader:** a busy colleague or leader wanting business impact, trade-off, and next step in plain prose. **Simple and pleasant by default; depth is opt-in.** Apply principles, concrete gotchas, and granular [examples](references/examples.md), never rigid templates.

## Align First & Offer Variants

Before drafting a big deliverable or sensitive message, ask 2 to 4 brief questions when unclear: what readers already know, exact decision sought, provable facts vs estimates to measure, and language/register (`tu`/`vous` in French). If tone or framing is uncertain, offer 2 to 3 short slice variants or [calibrate](../calibrate/SKILL.md) first.

## Core Rules

1. **Match language and reader first**: use the conversation language (default English; keep `tu`/`vous` in French). Lead with business impact ("so what") and a plain human name (`(Log4Shell)`) over raw CVEs or cold asks. Explain unfamiliar concepts before mechanics ("how"), pair risks with safeguards, and skip mechanics (_How it works_) leaders do not need.
1. **Select, never dump, and prove every metric**: pick 2 to 3 key points and 1 to 3 provable, baseline-anchored numbers with bold scan leads. When numbers are missing, use Today/After contrast cards, qualitative tables, or a pilot measurement plan instead of fabricating estimates.
1. **Keep pages airy**: write 1 to 2 sentence paragraphs with blank lines, sentence breaks inside multi-sentence cards (tables for `5+` items), and 3 to 4 crisp bullets. Avoid prose walls, `<= 9pt` multi-column cards, half-empty pages, and consulting chrome.
1. **Separate technical detail selectively**: keep prose free of inline backticks. Move flags, paths, or IDs into a bottom **Technical details** table only when multi-field scanning helps (skip forced README tables, 3-fact emails, and exec dashboard tables).
1. **Use restrained, native anchors**: rely on whitespace, native channel features (threads, PR checklists), and 1 to 2 `~/.agents/DESIGN.md` accent colors (zero rainbows, fake HTML banners, or doc KPI tile strips).
1. **Keep voice authentic and leak-free**: never leak instructions, style words, variant tags, or tool names (`"A calm database"`, `"Layout (Mermaid)"`, `"Draft B2"`; see [examples](references/examples.md)). Avoid em dashes, emojis (anywhere, including Chat), middot strips, AI clichés, fake emotional warmth, and assistant framing.
1. **Link authoritative sources**: close executive briefs with live-verified external sources (vendor advisories, standards, CERTs) even when internal scope is illustrative. Use clickable titles inline, above slide footers, or in thread replies; never invent URLs.

## Progressive Channel Examples & References

Load only the channel pack you need:

- **Messages, emails, status, PRs**: [examples/messages](references/examples/messages.md) (Chat `<= 60`–`80`w + thread; Email `<= 120`–`160`w, warm opener, 1–2 colored leads, selective `<hr>` table).
- **Docs, 2-page briefs, ADRs, READMEs**: [examples/docs](references/examples/docs.md) (titled 2-paragraph summary card, impact before mechanics, Quickstart-first READMEs).
- **Slides and big drafts**: [examples/slides](references/examples/slides.md) (`~35`–`75`w live, `~50`–`95`w async; validate [draft](../draft/SKILL.md) before [write](../write/SKILL.md) without expanding copy).
- **Spreadsheets**: [examples/sheets](references/examples/sheets.md) (1-page `Overview`, color scales, currency symbols, native Tables, `Sources` tab).
- **Index, outlines, starters**: [examples](references/examples.md), [outlines](references/outlines.md), [primitives](references/primitives.md), [report.md](templates/report.md), [report.html](templates/report.html). On tight rewrites, state outside the text what was cut and kept.

## Global Gotchas

- **Fabricated metrics kill trust**: even `[DRAFT]` guesses (hours saved, vendor quotes) backfire when leaders ask how they were measured.
- **Rigid pattern reuse feels robotic**: a bottom `<hr>` table fits an incident alert but weighs down a 3-fact reminder; an Executive Summary opens a 2-page brief but spoils a story deck.
- **Zero emojis anywhere**: never use emojis or status circles (`🟢`/`🟡`/`🔴`) in slides, docs, emails, PRs, or Chat.
- **French tone and Chat format**: stay politely neutral without fake intimacy (`J'ai beaucoup apprécié...`) or over-involved filler, name concrete subjects (`la facture`, not `Elle s'élève`), and use 2 to 3 bold-led bullets in Chat (never flat prose).
- **Page 1 disclaimers break flow**: place illustrative-scope notes quietly in **Technical details** or speaker notes instead of a standalone top box.

## Pre-Send Gate

Apply to long-form, public, or high-stakes deliverables; skip Vale and subagents on short 1:1 replies or chat unless asked.

1. **Lint**: `vale --no-global --config ~/.config/vale/.vale.ini --output=JSON <draft.md>` (omit `--config` if repo `.vale.ini` exists; use stdin `--ext=.html`/`.md` inside `.agents/`).
1. **Review and inspect**: run `fmind-review-human` (plus `fmind-review-visuals` on rendered assets per [subagent](../subagent/SKILL.md)) and inspect exported PNGs/PDFs directly.

## Documentation

- [Vale](https://docs.vale.sh/), [DESIGN.md](https://github.com/fmind/theme/blob/main/DESIGN.md), [WCAG 2.2](https://www.w3.org/WAI/WCAG22/quickref/)
- Companions: [calibrate](../calibrate/SKILL.md), [draft](../draft/SKILL.md), [write](../write/SKILL.md), [docs](../docs/SKILL.md), [proposal](../proposal/SKILL.md), [diagrams-as-code](../diagrams-as-code/SKILL.md), [trim](../skillify/references/trim.md), [subagent](../subagent/SKILL.md).
