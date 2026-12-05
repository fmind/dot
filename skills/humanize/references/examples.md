# Golden Examples (Progressive Disclosure)

Load only the channel pack you need for [humanize](../SKILL.md), [draft](../../draft/SKILL.md), [write](../../write/SKILL.md), and `fmind-review-human`. Imitate principles and rhythm ("show, don't tell"), never rigid templates.

| Surface                               | Pack                                       | What it shows                                                                                                                |
| :------------------------------------ | :----------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------- |
| **Chat, Email, Status**               | [messages](examples/messages.md)           | EN/FR Chat + thread, exec alert email, warm EN/FR customer follow-up (no forced table), status                               |
| **Team Pushback & GitHub PRs**        | [collaboration](examples/collaboration.md) | Shared `"Let's not..."` Chat pushback, humble question-led PR reviews (human links + code snippet, zero `Nit:`), PR bodies   |
| **2-Page Exec Brief, ADR, README**    | [docs](examples/docs.md)                   | Labeled 2-paragraph summary, impact before mechanics, sentence breaks in cards, external sources, Quickstart-first README    |
| **Slide Decks (`/draft` & `/write`)** | [slides](examples/slides.md)               | Concept-first story arc, Today/After contrast cards instead of fake metrics, diagram + subsection lead, speaker-note sources |
| **Google Sheets**                     | [sheets](examples/sheets.md)               | 4-tab executive-to-raw workbook, 3 KPI cards, single-hue color scales, currency symbols, native Table, `Sources` + Glossary  |

## Reader Lenses

| Reader                | First question              | Highlight first                                            |
| :-------------------- | :-------------------------- | :--------------------------------------------------------- |
| Colleague, PM, or Ops | What changes and why?       | Plain mental model, 2 to 3 crisp bullets, practical ask    |
| Busy leader (default) | Take-home, impact, ask?     | Recommendation, 1 to 3 figures vs baseline, risk, date     |
| Security lead         | Data movement and controls? | Data location, access model, fallback and audit controls   |
| Finance or buyer      | Total cost and commitment?  | Annual range, savings vs baseline, lock-in and upkeep      |
| Tech lead (opt-in)    | Reliability and Day-2 ops?  | Plain flow plus bottom technical table, rollback, ops load |

## Out-of-Place and Prompt-Leak Examples (All Surfaces)

Treat private instructions, audience briefs, scope constraints, and drafting chats as silent steering: never echo who a deliverable was prompted for, why a detail was left out, style words, tool names, or variant tags.

| Out-of-place draft                              | Better replacement                                         | Why                                 |
| :---------------------------------------------- | :--------------------------------------------------------- | :---------------------------------- |
| `## System layout (Mermaid)`                    | `## System layout`                                         | Focus on design, not tool           |
| `## Maturity (honest snapshot)`                 | `## Project maturity`                                      | Meta-commentary feels fake          |
| `A calm embedded database`                      | `An embedded graph database`                               | Style words hurt copy               |
| `CVE-2021-44228 lets JNDI...`                   | `Flaw (Log4Shell) risks 3 apps`                            | Impact + human name first           |
| Red HTML banner + `How it works`                | Plain opener + linked source (or tech table on dev briefs) | Banners look like AI slop           |
| `This document is for...` / `Brief for leaders` | State the topic and decision ask directly                  | Never echo private audience prompts |
| `We intentionally omit...` / `As we discussed`  | State scope neutrally without prompt narration             | Avoid discussion leakage            |
| Mixed `P0` and `Planned` pills in one column    | Separate columns or `Decision gate (P0)`                   | Max 1 pill per cell, tables only    |
