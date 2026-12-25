---
name: slides
description: "16:9 Google Slides story deck and visual layout examples."
---

# Slide Deck Examples (draft and write)

Targets for 16:9 Google Slides decks: short 2 to 5 word bold titles + 1-line lead, varied soft-pastel layouts, zero prose paragraphs, zero emojis, and zero invented metrics.

Include a top-right `DRAFT` pill while drafting, clickable italic _Source:_ above minimal footers, and speaker-note traceability.

## 1. Story deck arc

Open pitches with concepts before mechanics (5 slides for updates, more for deep pitches):

| Stage | Role                          | Layout variety                                           |
| :---- | :---------------------------- | :------------------------------------------------------- |
| 1     | **Cover** (`DRAFT` if draft)  | Left accent bar + quiet metadata                         |
| 2     | **Why Now** (no fake metrics) | 2 contrast cards (`Today` vs. `Target`)                  |
| 3     | **Core Concept & Fit**        | 3 to 5 box diagram + bullets, or 2x2 pastel quadrant     |
| 4     | **Verified Proof**            | `[Screenshot: ...]`, structure diagram, or 4-step flow   |
| 5     | **Safeguards & Limits**       | 2-column table (highlighted winner) + honest limits note |
| 6     | **Bounded Pilot & Ask**       | Step tiles + `Decision needed:` + `Risk & safeguard:`    |

Treat slides as a spoken backdrop (nuance belongs in speaker notes), running one subtraction pass to drop clutter and weak metrics.

## 2. Honest proof over invented metrics

- **Contrast cards (`Today` vs `Target`)**: 3 bold-led bullets per card instead of guessed ROI.
- **Qualitative option table**: compare verifiable dimensions (`Licensing`, `Data boundary`, `Lock-in`) with the winner tinted green.
- **Honest boundaries callout**: state real maturity limits upfront (`2 contributors, latest release gets security fixes.`).
- **Bounded 30-day pilot**: measure actual baselines on one squad before scaling.

## 3. Diagram + lead + speaker note pattern

Introduce bullets under a diagram with a bold subsection label and bold scan leads:

> **Title:** Case Walkthrough
>
> **Lead:** Follow one incident from **first alert** to **verified action closure**.
>
> _[4-step horizontal diagram image]_
>
> **In practice:**
>
> - **Cross-case recall:** query any ticket ID for past incidents on that service.
> - **Weekly follow-through:** surface stale waivers and open actions in one command.
>
> _Source: [Authoring Guide](https://example.test/docs/authoring)_
>
> **Footer:** `Deck Title  |  <Month YYYY>` (left) and `7 / 10` (right)
>
> **Speaker note:** `"Verified from authoring/ and retrieval/: ingest signals, link notes, query backlinks offline."`

## 4. Slide anti-patterns

| Reject                                               | Use instead                                                 | Why                             |
| :--------------------------------------------------- | :---------------------------------------------------------- | :------------------------------ |
| Invented `[DRAFT]` time-saved or cost figures        | Qualitative contrast or bounded pilot plan                  | Unprovable estimates hurt trust |
| Repeating `[DRAFT]` on metrics                       | One top-right `DRAFT` pill + `[DRAFT]` filename             | Clean visual hierarchy          |
| Undersized titles or tall half-empty cards           | Bold readable titles + card height matched to content       | Avoids empty bottom voids       |
| Floating pill kicker above every title               | Short 2 to 5 word bold title + 1-line lead                  | Keeps headers airy              |
| Variant or review tags in footers (`Draft B2`, etc.) | `Deck title  \|  <Month YYYY>` and `3 / 10`                 | Never leak draft/review tags    |
| Every slide packed with diagrams                     | Mix cards, tables, diagrams, charts, and 1-sentence bullets | Reduces visual fatigue          |
