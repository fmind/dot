# Document, Executive Brief, ADR, and README Examples

Use spacious layouts, impact first, labeled summary cards, clickable claim links, zero Page 1 disclaimers, zero emojis, and a closing **Sources** section.

## 1. Executive brief anatomy

- **Title + 1-line lead**: State topic and outcome directly, such as `Log4Shell Incident Response`.
- **Titled `Executive summary` card**: Use a soft tint and 2 plain paragraphs with human name before IDs, then calm status and dated ask.
- **Business impact first**: Group by stakeholder domain with status pills and blank lines, switching to a table at 5+ items (`Label: value`, no full-row tints).
- **Visual rhythm**: Vary tables, short bullets, and one **Main risk and safeguard** callout, reserving diagrams for complex flows.
- **External hygiene**: Round asset counts (`>20k`, `~50k`), omit contract caps and pricing, list tool categories, and frame options neutrally.
- **Bottom trust anchors**: Close with a **Technical details** table plus **Sources** (`* Title: link` bullets, never `A | B | C`).

## 2. Lightweight ADR & technical note

Follow [adr-rfc](../../../docs/references/adr-rfc.md) for section order and decision criteria.

Open with 2 plain paragraphs stating outcome and ask, then add a 2 to 3 option table highlighting `(Recommended)`.

Name one main risk and safeguard, and close with **Technical details**.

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

Structure, badges, and starter template live in [repository/docs.md](../../../docs/references/repository/docs.md#readme-standard).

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
