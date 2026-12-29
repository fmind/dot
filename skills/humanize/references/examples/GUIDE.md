---
name: examples
description: "Prompt-leak replacements and channel example packs (chat, email, PRs, docs)."
---

# Golden Examples (Progressive Disclosure)

Load only the active channel pack below for [write/draft](../../../write/references/draft.md), [write](../../../write/SKILL.md), and `fmind-review-human`.

Imitate principles and rhythm rather than rigid templates.

## Channel packs

- [collaboration](collaboration.md): Teammate updates, humble pushback, and GitHub PR prose examples.
- [docs](docs.md): Document, executive brief, ADR, and README layout and voice examples.
- [messages](messages.md): Chat message, email, and status update prose examples.

Presentation grammar for Sheets and Slides lives in [write/sheets](../../../write/references/sheets/GUIDE.md) and [write/slides](../../../write/references/slides/GUIDE.md).

## Out-of-Place and Prompt-Leak Examples (All Surfaces)

Treat private instructions, audience briefs, scope constraints, research logs, and drafting chats as silent steering.

Never echo who a deliverable was prompted for, how you searched, why a detail was omitted, style words, tool names, or variant tags.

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
