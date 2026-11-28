# Golden Examples (Progressive Disclosure)

Load only the channel pack you need for [humanize](../SKILL.md), [draft](../../draft/SKILL.md), [write](../../write/SKILL.md), and `fmind-review-human`. Imitate principles and rhythm ("show, don't tell"), never rigid templates.

| Surface                               | Pack                                       | What it shows                                                                                                                |
| :------------------------------------ | :----------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------- |
| **Chat, Email, Status**               | [messages](examples/messages.md)           | EN/FR Chat + thread, exec alert email, warm EN/FR customer follow-up (no forced table), status                               |
| **Team Pushback & GitHub PRs**        | [collaboration](examples/collaboration.md) | Shared `"Let's not..."` Chat pushback, humble question-led PR reviews (human links + code snippet, zero `Nit:`), PR bodies   |
| **2-Page Exec Brief, ADR, README**    | [docs](examples/docs.md)                   | Labeled 2-paragraph summary, impact before mechanics, sentence breaks in cards, external sources, Quickstart-first README    |
| **Slide Decks (`/draft` & `/write`)** | [slides](examples/slides.md)               | Concept-first story arc, Today/After contrast cards instead of fake metrics, diagram + subsection lead, speaker-note sources |
| **Google Sheets**                     | [sheets](examples/sheets.md)               | 4-tab executive-to-raw workbook, 3 KPI cards, single-hue color scales, currency symbols, native Table, `Sources` + Glossary  |

## Out-of-Place and Prompt-Leak Examples (All Surfaces)

Cut leaked instructions, style words, tool names, variant tags, any emojis, or unneeded mechanics:

| Out-of-place draft                  | Better replacement                      | Why                             |
| :---------------------------------- | :-------------------------------------- | :------------------------------ |
| `## System layout (Mermaid)`        | `## System layout`                      | Focus on design, not tool       |
| `## Maturity (honest snapshot)`     | `## Project maturity`                   | Meta-commentary feels fake      |
| `A calm embedded database`          | `An embedded graph database`            | Style words hurt copy           |
| `Draft B2 \| Confirm dates`         | Top-right `DRAFT` + `3 / 10`            | Variant tags clutter footer     |
| `CVE-2021-44228 lets JNDI...`       | `Flaw (Log4Shell) risks 3 apps`         | Impact + human name first       |
| Red HTML banner + `How it works`    | Plain opener + bottom table             | Banners look like AI slop       |
| `[DRAFT] Saves 14 h/week`           | `30-day pilot to measure handover time` | Unprovable estimates kill trust |
| Page 1 `Synthetic scope notice` box | Quiet row in **Technical details**      | Disclaimer boxes break flow     |
