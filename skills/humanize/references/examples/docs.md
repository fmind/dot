---
name: docs
description: "Document, executive brief, ADR, and README layout and voice examples."
---

# Document, Executive Brief, ADR, and README Examples

Targets for briefs, technical notes, ADRs, and READMEs: spacious layouts, impact first, labeled summary cards, clickable claim links, zero Page 1 disclaimers, zero emojis, and a closing **Sources** section.

## 1. Executive brief anatomy

- **Title + 1-line lead**: state topic and outcome directly (e.g. `Log4Shell Incident Response`).
- **Titled `Executive summary` card** (soft tint, 2 plain paragraphs): human name before IDs first, then calm status and dated ask.
- **Business impact first**: group by stakeholder domain with status pills and blank lines between sentences, switching to a table at 5+ items (`Label: value`, no full-row tints).
- **Visual rhythm**: vary formats (table, short bullets, one **Main risk and safeguard** callout) and reserve diagrams for complex flows.
- **External hygiene**: round asset counts (`>20k`, `~50k`), omit contract caps and pricing, list tool categories, and frame options neutrally.
- **Bottom trust anchors**: close with a **Technical details** table plus a **Sources** section (`* Title: link` bullets, never `A | B | C`).

## 2. Lightweight ADR & technical note

> # Approve European search rollout
>
> We recommend replacing our US search vendor with a self-hosted service in Belgium, starting a 3-day shadow run Monday before Friday's cutover.
>
> This clears Q4 compliance, triples speed (140 ms vs 420 ms), and cuts annual spend from €21,600 to ~€6,200.
>
> | Option                                 | Annual cost | Compliance | Trade-off |
> | :------------------------------------- | :---------- | :--------- | :-------- |
> | **Self-host in Belgium (Recommended)** | ~€6,200     | Ready      | ~2 h/mo   |
> | Keep US vendor                         | €21,600     | Blocks Q4  | None      |
>
> **Main risk:** relevance drop, mitigated by a 3-day shadow run and instant rollback ([benchmark](https://example.test/docs/search-test)).
>
> ## Technical details
>
> | Item    | Value          | Notes                                  |
> | :------ | :------------- | :------------------------------------- |
> | Service | search-gateway | Cloud Run `europe-west1` (Qdrant 1.13) |
> | Switch  | eu_qdrant      | Fallback: legacy                       |

## 3. Document anti-patterns

| Reject                                    | Use instead                                  | Why                               |
| :---------------------------------------- | :------------------------------------------- | :-------------------------------- |
| Unlabeled gray opener box                 | Titled **Executive summary** or **Summary**  | Reader knows its role immediately |
| Opening with defense layers or flags      | Plain 2-paragraph big-picture impact first   | Empathy for non-specialists       |
| Dense 2-column `<= 9pt` prose cards       | Single-column bullets or a clean table       | Tiny columns feel hostile         |
| Full-row tints or wall-of-text cells      | Line breaks, bold labels, small status pills | Fast scanning, low noise          |
| Pipe-separated link strip (`A \| B \| C`) | **Sources** (`* Title: link` bullets)        | Easy to scan and click            |
| Uncited trend or metric claims            | Inline link or footnote per important claim  | 1-click verification              |
| Page 1 disclaimer or trivial rollback     | Quiet row in bottom **Technical details**    | Preserves reading flow            |

## 4. Repository README

Structure, badges, and starter template live in [repository/references/readme.md](../../../docs/references/repository/references/readme.md).

Before (abstract filler):

> Applications often lose track of evolving state across sessions. Let us explore our calm architecture.

After (concrete outcome):

> Most databases overwrite old values the moment data changes, losing context when an app or agent needs to explain a past decision.
>
> fgraph stores knowledge as dated facts inside one portable file with zero servers and zero network calls.
>
> - **Time travel and receipts**: Rewind to any past state and see who changed it.
> - **Safe for AI agents**: Read-only by default, with safe retries and audited undo.
> - **One file, three languages**: Native Python, Go, and TypeScript share the same file.
