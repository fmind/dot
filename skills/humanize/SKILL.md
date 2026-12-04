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

Human-facing voice and visual restraint. **Default reader:** a busy colleague or leader wanting impact, trade-offs, and next steps in plain prose. **Simple by default; depth is opt-in.** Treat rules and [examples](references/examples.md) as guidance, not rigid templates; adapt to topic, reader, and decision.

## Align First & Offer Variants

Default new docs to **Working Draft** unless formal/external delivery is requested. Before any Doc, Sheet, or Deck, share a 10-line outline (mode, structure, cap, exclusions) and confirm reader context, decision sought, verified facts vs estimates, and register (`tu`/`vous` in FR). If framing is unclear, offer 2 to 3 slice variants or [calibrate](../calibrate/SKILL.md).

## Core Rules

1. **Match language and lead with impact**: match the thread language (`tu`/`vous` in FR). Open with business impact ("so what") and a human name (`(Log4Shell)`) before raw IDs or mechanics; explain new concepts first and pair risks with safeguards.
1. **Select, prove, and challenge**: filter out internal plumbing, telemetry, version matrices, and hardware flags for leaders. Pick 2 to 3 points and 1 to 3 verified numbers with bold leads; never invent metrics or dates (use `[TARGET]`, `[DATE - TBC]`, `[$ TBC]` in drafts; suggest update times in chat). Surface trade-offs, blind spots, and ideas.
1. **Keep pages airy and clear**: use short natural titles; never compress to shorthand to force 1 page. Keep paragraphs to 1 to 2 sentences (`<= 45`w, sentences `<= 30`w) with blank lines, card sentence breaks, tables at `5+` items, and 1 to 2 `~/.agents/DESIGN.md` accents. Avoid prose walls, `<= 9pt` cards, emojis, em dashes, middot strips, AI clichés, fake warmth, and prompt/tool/variant leaks ([leak table](references/examples.md#out-of-place-and-prompt-leak-examples-all-surfaces)).
1. **Separate technical detail selectively**: omit inline backticks in stakeholder prose (monospace only for literal commands, flags, or paths in tech docs). Put flags, paths, or IDs in a bottom **Technical details** table when multi-field scanning helps (skip on exec emails, forced README tables, short reminders).
1. **Link real sources**: place `Sources` by medium (`Sources` tab on Docs/Sheets, closing section on briefs, speaker notes on slides). Link products, repos, consoles, and advisories on first mention by name (no bare URLs, `"here"`, or guessed URLs), using muted `(source: [Label](url))` on unlinked claims.

## Channel Examples & Primitives

Load only the active pack ([examples & leaks](references/examples.md), [primitives](references/primitives.md), [report.md](templates/report.md), [report.html](templates/report.html)):

- **Chat & email**: [messages](references/examples/messages.md) (EN/FR Chat `~50-80`w + thread; Email `~120-160`w, polite French, selective `<hr>`).
- **Pushback & PRs**: [collaboration](references/examples/collaboration.md) (`"Let's not..."` pushback, question-led PR reviews with links/snippets, zero `Nit:`).
- **Docs & READMEs**: [docs](references/examples/docs.md) (titled 2-paragraph summary, impact first, card breaks, Quickstart-first READMEs).
- **Slides & drafts**: [slides](references/examples/slides.md) (`~35-75`w live, `~50-95`w async; concept-first arc; [draft](../draft/SKILL.md) before [write](../write/SKILL.md)).
- **Sheets**: [sheets](references/examples/sheets.md) (1-page `Overview`, 3 KPI cards, single-hue scales, `$`/`€`, native Tables, `Sources` tab).

State cuts outside tight rewrites. Never cross-apply channel patterns (`<hr>` tables on reminders, Exec Summaries on story decks, or Page 1 synthetic disclaimer boxes).

## Pre-Send Gate

Apply to long-form, public, or high-stakes work; skip on short 1:1 replies unless asked.

1. **Lint (mechanical only)**: `vale --no-global --config ~/.config/vale/.vale.ini --output=JSON <draft.md>` (omit `--config` when repo `.vale.ini` loads `Fmind`; stdin `--ext=.html`/`.md` inside `.agents/`). Keep Vale mechanical (em dashes, emojis, middot strips); skip word blacklists.
1. **Review and inspect**: run `fmind-review-human` (plus `fmind-review-visuals` on renders per [subagent](../subagent/SKILL.md)) and inspect exported PNGs/PDFs.

## Documentation

- [Vale](https://docs.vale.sh/), [DESIGN.md](https://github.com/fmind/theme/blob/main/DESIGN.md), [WCAG 2.2](https://www.w3.org/WAI/WCAG22/quickref/)
- Companions: [calibrate](../calibrate/SKILL.md), [draft](../draft/SKILL.md), [write](../write/SKILL.md), [docs](../docs/SKILL.md), [proposal](../proposal/SKILL.md), [diagrams-as-code](../diagrams-as-code/SKILL.md), [trim](../skillify/references/trim.md), [subagent](../subagent/SKILL.md).
