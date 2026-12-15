# Slide Deck Examples (`/draft` and `/write`)

Calibrated targets for 16:9 Typst and Google Slides decks: short 2 to 5 word bold blue titles + 1-line emphasis lead, varied soft-pastel layouts, zero prose paragraphs, zero emojis, zero invented metrics, clean top-right `DRAFT` pill while drafting, clickable italic _Source:_ lines above minimal footers, and public traceability in speaker notes.

## 1. Story Deck Arc (Concept Before Mechanics)

Do **not** open a pitch or adoption deck with an Executive Summary that introduces concepts before the reader understands them. Earn architecture slides through flexible story stages (compress to 5 slides for quick updates, expand for deeper pitches):

| Stage | Role                                                               | Layout variety                                                                           |
| :---- | :----------------------------------------------------------------- | :--------------------------------------------------------------------------------------- |
| 1     | **Cover** (value-focused subtitle, clean `DRAFT` pill if drafting) | Left accent bar + quiet metadata                                                         |
| 2     | **Why Now** (pain vs. target outcome without fake metrics)         | 2 large contrast cards (`Today` vs. `Target`)                                            |
| 3     | **Core Concept & Fit** (explain unfamiliar ideas and coexistence)  | Simple 3 to 5 box diagram + bullets, or 2x2 pastel quadrant cards                        |
| 4     | **Verified Proof** (real captures, structure, or concrete flow)    | Capture placeholder (`[Screenshot: ...]`), structure diagram, or 4-step walkthrough flow |
| 5     | **Safeguards & Limits** (boundaries and honest trade-offs)         | Clean 2-column table or comparison table (highlighted winner) + honest limits callout    |
| 6     | **Bounded Pilot & Ask** (measure real impact before scaling)       | Short step tiles + clear `Decision needed:` + `Risk & safeguard:`                        |

## 2. Replacing Invented Metrics With Honest Proof

Never fabricate hours saved, team costs, or adoption targets even with `[DRAFT]` tags. When hard numbers do not exist yet, prove value honestly:

- **Contrast cards (`Today` vs `With Shared Memory`)**: 3 crisp bold-led bullets per card (`**Scattered context** across tickets, chat, and personal notes.`).
- **Qualitative option table**: compare real, verifiable dimensions (`Licensing`, `Data boundary`, `Lock-in & AI fit`) and highlight the recommended row in soft green.
- **Honest boundaries callout**: state real maturity constraints upfront (`Small upstream team: 2 contributors; latest release gets security fixes.`).
- **Bounded 30-day pilot**: propose measuring actual baselines on one squad before scaling instead of guessing ROI upfront.
- **Spoken backdrop and final subtraction pass**: treat slides as a spoken backdrop (short scannable bullets, nuance in speaker notes) and run one final subtraction pass to cut low-value metrics, jargon, and visual clutter even after reviews pass.

## 3. Diagram + Subsection Lead + Speaker Note Pattern

Whenever bullets sit under a diagram, introduce them with a bold subsection label (`Why it matters:`, `In practice:`, `Steps:`) and bold the first 2 to 3 scan words on every bullet:

> **Title:** Case Walkthrough
>
> **Lead:** Follow one incident from **first alert** to **verified action closure**.
>
> _[4-step horizontal diagram image]_
>
> **In practice:**
>
> - **Cross-case recall:** query any ticket ID to see every past incident on that service.
> - **Weekly follow-through:** surface stale waivers and open actions in one command.
>
> _Source: [Authoring Guide](https://fmind.github.io/brain-framework/authoring/)_
>
> **Footer:** `Security Brain Adoption  |  Nov 2026` (left) and `7 / 10` (right)
>
> **Speaker note:** `"Operational flow verified from authoring/ and retrieval/: ingest signals, link Markdown notes, query backlinks offline, review stale actions."`

## 4. Slide Anti-Patterns

| Reject                                               | Use instead                                                       | Why                                      |
| :--------------------------------------------------- | :---------------------------------------------------------------- | :--------------------------------------- |
| Invented `[DRAFT]` time-saved or cost figures        | Qualitative contrast or bounded pilot measurement plan            | Unprovable estimates destroy credibility |
| Repeating `[DRAFT]` on metrics                       | One top-right `DRAFT` pill + `[DRAFT]` filename                   | Clean visual hierarchy                   |
| Undersized card titles or tall half-empty cards      | Bold readable titles + card height matched to content             | Prevents ugly empty bottom voids         |
| Floating pill kicker above every title               | Short 2 to 5 word bold title + 1-line lead                        | Keeps headers airy                       |
| Variant or review tags in footers (`Draft B2`, etc.) | `Deck title  \|  Nov 2026` and `3 / 10`                           | Never leak variant or review tags        |
| Every slide packed with diagrams                     | Mix cards, tables, diagrams, charts, and 1-sentence bullet slides | Reduces visual fatigue                   |
