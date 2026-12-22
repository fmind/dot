# Document, Executive Brief, ADR, and README Examples

Calibrated targets for executive briefs, technical notes, ADRs, and READMEs: spacious layouts, impact before mechanics, labeled summary cards, blank lines between card sentences (5+ items switch to a table), zero Page 1 disclaimer boxes, zero emojis, and clickable sources at the end.

## 1. Executive brief anatomy

Use on leadership briefs where readers scan impact, plan, decisions, and trust anchors in under 2 minutes:

### Opener and summary card

1. **Title + 1-line lead**: state the topic and outcome directly (such as `Log4Shell Incident Response` / `Containment and patching plan across three customer systems.`).
1. **Titled `Executive summary` card** (soft accent tint, **2 plain paragraphs**):
   - Paragraph 1: plain threat or opportunity using a human name (Log4Shell) before raw IDs.
   - Paragraph 2: calm status or safeguard, followed by the exact dated decision ask.

### Body flow and trust anchors

1. **Business impact first**: group by stakeholder domain (Checkout, Stores, Logistics) with status pills and **blank lines between sentences** inside cards.
1. **Compact tables at scale**: switch from cards to a table at 5+ items.
1. **Visual rhythm**: vary formats (3 to 4 stage flow, schedule table, decision bullets, and one **Main risk and safeguard** callout).
1. **Bottom trust anchors**: close with a compact **Technical details** table (IDs, versions, controls, or a quiet scope note) plus clickable **External sources**.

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

| Reject                                | Use instead                                    | Why                                  |
| :------------------------------------ | :--------------------------------------------- | :----------------------------------- |
| Unlabeled gray opener box             | Titled **Executive summary** or **Summary**    | Reader immediately knows its role    |
| Opening with defense layers or flags  | Plain 2-paragraph big-picture impact first     | Empathy for non-specialist readers   |
| Dense 2-column <= 9pt prose cards     | Single-column bullets or a clean table         | Tiny multi-column boxes feel hostile |
| Page 1 disclaimer or scope-notice box | Quiet row inside bottom **Technical details**  | Preserves executive reading flow     |
| Rollback section on trivial changes   | Include rollback only when reversal is complex | Cut boilerplate that adds no value   |

## 4. Repository README

For `Lean / Solo`, private, and Zensical repos, default to a plain README (title, 1-sentence outcome, 1 to 2 plain paragraphs, Quickstart, and license) without logos, badges, diagrams, or `When not to use`.

For flagship OSS repos, sequence: centered SVG logo + name + 1-line outcome + 3 to 4 badges -> 2 plain paragraphs + 3 bold-led bullets -> early **Quickstart** (+ optional VHS GIF) -> **How it works** (mini C1/C2 diagram + 3 to 4 bullets) -> **When not to use** -> single-line footer links.

Before (abstract filler opener + architecture ahead of Quickstart):

> Applications and AI agents often lose track of evolving state across sessions. Let us explore how our calm architecture solves this problem in 30 seconds.

After (concrete plain opener + immediate value):

> Most databases and note files overwrite old values the moment data changes. When an application or AI assistant needs to explain a past decision, the original context is gone.
>
> fgraph stores knowledge as dated facts inside a single portable database file with zero servers and zero network calls.
>
> - **Time travel and receipts:** Rewind to any past state and see who changed it.
> - **Safe for AI agents:** Read-only by default, with safe retries and audited undo.
> - **One file, three languages:** Native Python, Go, and TypeScript share the same file.

Never force a bottom Technical details table, a long Project Map table, or standalone uncompared Benchmarks onto a README.
