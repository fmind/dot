# Document, Executive Brief, ADR, and README Examples

Calibrated targets for multi-page executive briefs, technical notes, ADRs, and repository READMEs: spacious layouts, business impact ("so what") before mechanics ("how"), explicitly labeled summary cards, sentence breaks inside cards (`5+` items switch to a table), zero Page 1 disclaimer boxes, zero emojis, and clickable external sources at the end.

## 1. Two-Page Executive Response Brief (Anatomy)

Use on leadership briefs where readers scan for impact, plan, decisions, and trust anchors in under 2 minutes:

1. **Title + 1-line lead** (`Log4Shell Incident Response` / `Coordinated containment and patching plan for security leadership.`).
1. **Explicitly titled `Executive summary` card** (soft blue tint, blue left border, **2 plain paragraphs**):
   - Paragraph 1: plain business threat with a human name (`Log4Shell`), never a raw CVE code or protocol mechanics.
   - Paragraph 2: calm status reassurance (`We see no signs of compromise today`), active shield, and exact dated approval ask.
1. **Business impact ("so what") first**: 3 scannable domain cards (`Checkout`, `Stores`, `Logistics`) with status pills and **a blank line between sentence 1 and sentence 2** inside each card. Switch to a compact table at `5+` items.
1. **Visual rhythm**: simple 4-stage horizontal flow (`1. Contain edge` -> `2. Map estate` -> `3. Patch live` -> `4. Harden`) on Page 1, followed on Page 2 by a phased schedule table (tinted status pills), short tier-by-tier decision bullets, and a warning-bordered **Main risk and safeguard** callout (amber by default; red on active security incidents).
1. **Bottom trust anchors**: compact **Technical details** table (CVE, target version, interim controls, subtle illustrative-scope row instead of a Page 1 disclaimer box) plus a clickable **External sources** bar (vendor advisory, CVE record, CISA, CERT-FR / ANSSI).

## 2. Lightweight ADR & Technical Note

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

## 3. Document Anti-Patterns

| Reject                                                | Use instead                                                 | Why                                  |
| :---------------------------------------------------- | :---------------------------------------------------------- | :----------------------------------- |
| Unlabeled gray opener box                             | Explicitly titled **Executive summary** or **Summary** card | Reader immediately knows its role    |
| Opening with defense layers or host-collector flags   | Plain 2-paragraph big-picture impact first                  | Empathy for non-specialist readers   |
| Dense 2-column `<= 9pt` prose cards                   | Generous single-column bullets or a clean table             | Tiny multi-column boxes feel hostile |
| Standalone Page 1 `Synthetic scope notice` box        | Quiet row inside bottom **Technical details**               | Preserves executive reading flow     |
| Forced `Rollback path (< 1 day) & reversal threshold` | Include rollback only when reversal is non-trivial          | Cut boilerplate that adds no value   |

## 4. Repository README

For `Lean / Solo`, private, and Zensical-backed repos, default to a plain README (title, 1-sentence concrete outcome, 1 to 2 plain paragraphs, concrete Quickstart, license link; skip logos, badges, diagrams, and `When not to use`).

For public flagship OSS repos, structure as: centered SVG logo + project name + 1-line concrete outcome + 3 to 4 verified badges -> 2 concrete plain paragraphs + 3 crisp (~10-word) bold-led bullets -> early concrete **Quickstart** (+ optional compact VHS terminal demo GIF) -> **How it works** (dark-mode-safe framed mini C1/C2 diagram + 3 to 4 bullets) -> **When not to use** -> single-line footer links.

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
