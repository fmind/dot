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

Single source of truth for human-facing voice, simplicity, and visual restraint. **Default reader:** a busy colleague or leader wanting business impact, trade-off, and next step in plain prose. **Simple and pleasant by default; depth is opt-in.** Apply principles and granular [examples](references/examples.md), never rigid templates.

## Align First & Offer Variants

Default new docs to a light **Working Draft** unless formal or external delivery is requested. Before generating any Google Doc, Sheet, or Deck, share a 10-line outline (mode, sections/tabs/columns, length cap, and out-of-scope items) and confirm what readers know, exact decision sought, provable facts vs estimates, and language/register (`tu`/`vous` in French). If tone or framing is uncertain, offer 2 to 3 short slice variants or [calibrate](../calibrate/SKILL.md) first.

## Core Rules

1. **Match language and lead with impact**: use the target room, thread, or conversation language (keep `tu`/`vous` in French). Open with business impact ("so what") and a human name (`(Log4Shell)`) before raw IDs or mechanics; explain unfamiliar concepts first and pair risks with safeguards.
1. **Select, never dump, and prove every metric**: run a mandatory **audience filter** before writing so every fact matches what the recipient actually cares about (drop raw telemetry, version matrices, hardware/JVM flags, or internal plumbing for leaders and non-owning peers). Pick 2 to 3 key points and 1 to 3 baseline-anchored numbers with bold scan leads; never invent unprovable metrics or unapproved deadlines/commitments (suggest update times in chat instead).
1. **Keep pages airy and authentic**: use 1 to 2 sentence paragraphs (`<= 45` words, sentences `<= 30` words) with blank lines, sentence breaks inside multi-sentence cards (switch to tables at `5+` items), and 1 to 2 `~/.agents/DESIGN.md` accents. Avoid prose walls, `<= 9pt` cards, emojis (anywhere, including Chat), em dashes, middot strips, AI clichés, fake emotional warmth, and prompt/tool/variant leaks ([leak table](references/examples.md#out-of-place-and-prompt-leak-examples-all-surfaces)).
1. **Separate technical detail selectively**: keep non-dev stakeholder prose free of inline backticks (reserve monospace in technical docs for literal commands, flags, or paths); move flags, paths, or raw IDs into a bottom **Technical details** table only for engineering or technical recipients when multi-field scanning helps (skip bottom technical tables on CISO/executive emails, forced README tables, and 3-fact reminders).
1. **Link people to real sources**: include sources by medium (`Sources` tab on multi-tab `.gdoc` or closing `Sources` panel on 1 to 2 page briefs, speaker notes on slides, `Sources` tab on Sheets, or `Annex` fallback). Link products, repos, consoles, docs, and advisories on first mention using human names (never bare `path:line`, bare URLs, `"here"`, or guessed URLs), and add a muted italic `(source: [Label](url))` on factual claims not already linked in that sentence.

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
