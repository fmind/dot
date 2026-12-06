# Golden Examples (Progressive Disclosure)

Load only the channel pack you need for [humanize](../SKILL.md), [draft](../../draft/SKILL.md), [write](../../write/SKILL.md), and `fmind-review-human`. Imitate principles and rhythm ("show, don't tell"), never rigid templates.

| Surface                               | Pack                                       | What it shows                                                                                                                             |
| :------------------------------------ | :----------------------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------- |
| **Chat, Email, Status, Public Posts** | [messages](examples/messages.md)           | Natural EN/FR Chat pings and updates + threads, executive alert email, warm EN/FR customer follow-up, status, public post                 |
| **Teammates, Pushback & GitHub PRs**  | [collaboration](examples/collaboration.md) | Investigation takeaways, peer trade-off asks, shared `"Let's not..."` pushback, humble question-led PR reviews (human links, zero `Nit:`) |
| **2-Page Exec Brief, ADR, README**    | [docs](examples/docs.md)                   | Labeled 2-paragraph summary, impact before mechanics, sentence breaks in cards, external sources, Quickstart-first README                 |
| **Slide Decks (`/draft` & `/write`)** | [slides](examples/slides.md)               | Concept-first story arc, Today/After contrast cards instead of fake metrics, diagram + subsection lead, speaker-note sources              |
| **Google Sheets**                     | [sheets](examples/sheets.md)               | 4-tab executive-to-raw workbook hierarchy, 3 KPI cards, single-hue color scales, currency symbols, native charts, `Sources` + Glossary    |

## Reader Lenses

| Reader                    | First question                         | Highlight first                                            |
| :------------------------ | :------------------------------------- | :--------------------------------------------------------- |
| Teammate or peer engineer | Takeaway and what do you need from me? | Verdict first, practical impact, concrete ask, trace link  |
| Colleague, PM, or Ops     | What changes and why?                  | Plain mental model, 2 to 3 crisp points, practical ask     |
| Busy leader               | Take-home, impact, ask?                | Recommendation, 1 to 3 figures vs baseline, risk, timing   |
| Security lead             | Data movement and controls?            | Data location, access model, fallback and audit controls   |
| Finance or buyer          | Total cost and commitment?             | Annual range, savings vs baseline, lock-in and upkeep      |
| Tech lead (opt-in depth)  | Reliability and Day-2 ops?             | Plain flow plus bottom technical table, rollback, ops load |
| Public reader (OSS, blog) | Why care and can I verify it?          | Concrete takeaway, real example or link, zero hype/leaks   |

## Out-of-Place and Prompt-Leak Examples (All Surfaces)

Treat private instructions, audience briefs, scope constraints, research logs, and drafting chats as silent steering: never echo who a deliverable was prompted for, how you searched for the answer, why a detail was left out, style words, tool names, or variant tags.

| Out-of-place draft                                      | Better replacement                                         | Why                                 |
| :------------------------------------------------------ | :--------------------------------------------------------- | :---------------------------------- |
| `I checked 4 files, ran git blame, and grepped logs...` | `The timeout comes from the 10s retry cap (in thread).`    | Share the takeaway, not your trail  |
| `## System layout (Mermaid)`                            | `## System layout`                                         | Focus on design, not tool           |
| `## Maturity (honest snapshot)`                         | `## Project maturity`                                      | Meta-commentary feels fake          |
| `A calm embedded database`                              | `An embedded graph database`                               | Style words hurt copy               |
| `CVE-2021-44228 lets JNDI...`                           | `Flaw (Log4Shell) risks 3 apps`                            | Impact + human name first           |
| Red HTML banner + `How it works`                        | Plain opener + linked source (or tech table on dev briefs) | Banners look like AI slop           |
| `This document is for...` / `Brief for leaders`         | State the topic and decision ask directly                  | Never echo private audience prompts |
| `We intentionally omit...` / `As we discussed`          | State scope neutrally without prompt narration             | Avoid discussion leakage            |
| Mixed `P0` and `Planned` pills in one column            | Separate columns or `Decision gate (P0)`                   | Max 1 pill per cell, tables only    |
| `It's not just a cache; it's a paradigm shift.`         | `It cuts search latency from 420 ms to 140 ms.`            | Drop contrastive hype; state facts  |
| `Let's delve into how we leverage this landscape.`      | `Here is how the sync job handles retries.`                | Plain verbs beat inflated AI filler |
| `In today's fast-paced world, security matters.`        | `Three public apps depend on a vulnerable library.`        | Cut throat-clearing; open on stakes |
| `In short, this unlocks seamless next-level value.`     | _(Delete and end on the concrete ask or link)_             | Hollow summary closers dilute trust |
