# Slide Deck Examples (`/draft` and `/write`)

Calibrated targets for 16:9 Typst and Google Slides decks: short 2 to 5 word bold blue titles + 1-line emphasis lead, varied soft-pastel layouts, zero prose paragraphs, zero emojis, zero invented metrics, clean top-right `DRAFT` pill while drafting, clickable italic _Source:_ lines above minimal footers, and public traceability in speaker notes.

## 1. Story Deck Arc (Concept Before Mechanics)

Do **not** open a leadership pitch or adoption deck with an Executive Summary that introduces concepts before the reader understands them. Earn architecture slides through a clear story:

| Slide | Role                                                             | Layout variety                                                                               |
| :---- | :--------------------------------------------------------------- | :------------------------------------------------------------------------------------------- |
| 1     | **Cover** (value-focused subtitle, clean top-right `DRAFT` pill) | Left blue accent bar + quiet meta                                                            |
| 2     | **Why Now** (pain vs target outcome without fake metrics)        | 2 large contrast cards (`Today` red vs `Target` green)                                       |
| 3     | **Core Concept** (explain unfamiliar terms before tool details)  | Simple 3 to 5 box diagram + `Why it matters:` + 3 bullets                                    |
| 4     | **How It Fits** (coexistence with existing platforms)            | 2x2 pastel quadrant cards (`>= 20pt` bold titles)                                            |
| 5     | **Tool / Solution Overview** (verified public facts only)        | Capture placeholder (`[Screenshot: ...]`) + `Verified facts:`                                |
| 6     | **Core Structure** (now that context is earned)                  | Clean structure diagram + 1-line summary banner                                              |
| 7     | **Walkthrough** (end-to-end concrete flow)                       | 4-step flow diagram + `In practice:` + 2 bold-led bullets                                    |
| 8     | **Controls / Safeguards** (concrete, verifiable boundaries)      | Clean 2-column tonal table                                                                   |
| 9     | **Options & Limits** (honest qualitative trade-offs)             | Tonal comparison table (green winner) + yellow limits box                                    |
| 10    | **Bounded Pilot & Ask** (measure real impact first)              | 3 step tiles + blue `Decision needed:` + amber `Risk & safeguard:` (red on active incidents) |

## 2. Replacing Invented Metrics With Honest Proof

Never fabricate hours saved, team costs, or adoption targets even with `[DRAFT]` tags. When hard numbers do not exist yet, prove value honestly:

- **Contrast cards (`Today` vs `With Shared Memory`)**: 3 crisp bold-led bullets per card (`**Scattered context** across tickets, chat, and personal notes.`).
- **Qualitative option table**: compare real, verifiable dimensions (`Licensing`, `Data boundary`, `Lock-in & AI fit`) and highlight the recommended row in soft green.
- **Honest boundaries callout**: state real maturity constraints upfront (`Small upstream team: 2 contributors; latest release gets security fixes.`).
- **Bounded 30-day pilot**: propose measuring actual baselines on one squad before scaling instead of guessing ROI upfront.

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

| Reject                                         | Use instead                                                       | Why                                      |
| :--------------------------------------------- | :---------------------------------------------------------------- | :--------------------------------------- |
| `[DRAFT] 45 min -> 8 min` or `[DRAFT] EUR 36k` | Qualitative contrast or 30-day pilot measurement plan             | Unprovable estimates destroy credibility |
| Repeating `[DRAFT]` on metrics                 | One top-right `DRAFT` pill + `[DRAFT]` filename                   | Clean visual hierarchy                   |
| Card titles `< 18pt` or tall half-empty cards  | `>= 20pt` bold titles + height matched to content                 | Prevents ugly empty bottom voids         |
| Floating pill kicker above every title         | Short 1 to 3 word bold blue title + 1-line lead                   | Keeps headers airy                       |
| `Draft B2 \| Confirm dates` in footer          | `Deck title  \|  Nov 2026` and `3 / 10`                           | Never leak variant or review tags        |
| Every slide packed with diagrams               | Mix cards, tables, diagrams, charts, and 1-sentence bullet slides | Reduces visual fatigue                   |
