# Document, Executive Brief, ADR, and README Examples

Calibrated targets for executive briefs, technical notes, ADRs, and READMEs: spacious layouts, impact before mechanics, labeled summary cards, optional diagrams, blank lines between card sentences (5+ items switch to a table), clickable claim links, zero Page 1 disclaimer boxes, zero emojis, and a closing **Sources** section.

## 1. Executive brief anatomy

Use on leadership briefs where readers scan impact, plan, decisions, and trust anchors in under 2 minutes:

### Opener and summary card

1. **Title + 1-line lead**: state the topic and outcome directly (such as `Log4Shell Incident Response` / `Containment and patching plan across three customer systems.`).
1. **Titled `Executive summary` card** (soft accent tint, **2 plain paragraphs**):
   - Paragraph 1: plain threat or opportunity using a human name (Log4Shell) before raw IDs.
   - Paragraph 2: calm status or safeguard, followed by the exact dated decision ask.

### Body flow and trust anchors

1. **Business impact first**: group by stakeholder domain (Checkout, Stores, Logistics) with status pills and **blank lines between sentences** inside cards.
1. **Compact tables at scale**: switch from cards to a table at 5+ items, keeping one point per line (`Label: value`), bold micro-labels, and one pill badge per status cell without full-row tints.
1. **Visual rhythm and optional diagrams**: vary formats (table, short bullets, and one **Main risk and safeguard** callout); skip diagrams on short working docs and add them only for complex flows.
1. **External and NDA hygiene**: round asset counts (`>20k`, `~50k`, `>3k`), drop contract caps and pricing notes, list tool categories over full stacks, and frame options neutrally.
1. **Bottom trust anchors**: close with a compact **Technical details** table (IDs, versions, controls, or a quiet scope note) plus inline claim links and a dedicated **Sources** section (`* Title: link` bullets, never `A | B | C`).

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

| Reject                                     | Use instead                                     | Why                                  |
| :----------------------------------------- | :---------------------------------------------- | :----------------------------------- |
| Unlabeled gray opener box                  | Titled **Executive summary** or **Summary**     | Reader immediately knows its role    |
| Opening with defense layers or flags       | Plain 2-paragraph big-picture impact first      | Empathy for non-specialist readers   |
| Dense 2-column <= 9pt prose cards          | Single-column bullets or a clean table          | Tiny multi-column boxes feel hostile |
| Full-row tints or wall-of-text table cells | Line breaks, bold labels, small status pills    | Scans fast with zero noise           |
| Pipe-separated link strip (`A \| B \| C`)  | Dedicated **Sources** (`* Title: link` bullets) | Easy to scan and click               |
| Uncited trend or metric claims             | Inline link or footnote on each important claim | 1-click claim verification           |
| Diagrams forced on short working docs      | Tables or bullets; diagrams for complex flows   | Avoids overkill                      |
| Page 1 disclaimer or scope-notice box      | Quiet row inside bottom **Technical details**   | Preserves executive reading flow     |
| Rollback section on trivial changes        | Include rollback only when reversal is complex  | Cut boilerplate that adds no value   |

## 4. Repository README

Structure, badge selection, flat heading rules, and starter template live in [repository/references/readme.md](../../../docs/references/repository/references/readme.md).

Before (abstract filler opener):

> Applications often lose track of evolving state across sessions. Let us explore our calm architecture.

After (concrete outcome):

> Most databases and note files overwrite old values the moment data changes.
>
> When an application or AI assistant needs to explain a past decision, the original context is gone.
>
> fgraph stores knowledge as dated facts inside a single portable database file with zero servers and zero network calls.
>
> - **Time travel and receipts**: Rewind to any past state and see who changed it.
> - **Safe for AI agents**: Read-only by default, with safe retries and audited undo.
> - **One file, three languages**: Native Python, Go, and TypeScript share the same file.
