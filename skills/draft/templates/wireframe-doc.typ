// Spacious near-final /draft document and ADR starter: top blue accent bar, clean DRAFT badge,
// two-paragraph plain big-picture summary card, mixed visual hints (green recommended row, colored status),
// and Technical details cleanly at the bottom. Drop any section that does not help the reader.
#import "fmind.typ": *

#set page(
  paper: "a4",
  margin: (x: 20mm, top: 20mm, bottom: 20mm),
  fill: colors.canvas,
  background: place(top + left, rect(width: 100%, height: 5pt, fill: colors.primary)),
  header: context {
    if counter(page).get().first() > 1 {
      grid(
        columns: (1fr, auto),
        align: (left + horizon, right + horizon),
        text(size: 9pt, fill: colors.muted)[Architecture Proposal  |  European Document Search],
        box(
          fill: colors.warning-surface,
          radius: 999pt,
          inset: (x: 8pt, y: 2.5pt),
          text(size: 8.5pt, weight: "bold", fill: colors.warning)[DRAFT],
        ),
      )
    }
  },
  footer: context {
    let p = counter(page).get().first()
    let total = counter(page).final().first()
    grid(
      columns: (1fr, auto),
      text(size: 9pt, fill: colors.muted)[Prepared for Engineering Leadership  |  Nov 2026],
      text(size: 9pt, fill: colors.muted)[#p / #total],
    )
  },
)
#set text(font: sans-font, size: 10.5pt, fill: colors.foreground)
#set par(leading: 0.72em, spacing: 0.95em)
#show link: set text(fill: colors.primary, weight: "semibold")

#let section-head(label) = {
  v(14pt)
  text(size: 13.5pt, weight: "bold", fill: colors.primary, label)
  v(4pt)
}

#let status-pill(label, bg: colors.success-surface, fg: colors.success) = box(
  fill: bg,
  radius: 999pt,
  inset: (x: 8pt, y: 2.5pt),
  text(size: 9pt, weight: "semibold", fill: fg, label),
)

#grid(
  columns: (1fr, auto),
  align: (left + top, right + top),
  column-gutter: 12pt,
  stack(
    spacing: 5pt,
    text(size: 21pt, weight: "bold", fill: colors.primary)[Move Document Search to Europe],
    text(size: 11.5pt, fill: colors.muted)[Clear Q4 compliance while cutting recurring search costs by 71%.],
  ),
  box(
    fill: colors.warning-surface,
    radius: 999pt,
    inset: (x: 10pt, y: 3.5pt),
    text(size: 9.5pt, weight: "bold", fill: colors.warning)[DRAFT],
  ),
)

#v(12pt)

// Two plain big-picture paragraphs first; avoid dumping low-level mechanics in sentence 1.
#box(
  width: 100%,
  fill: colors.selection,
  stroke: (left: 4pt + colors.primary),
  radius: (right: 10pt),
  inset: (x: 15pt, y: 12pt),
)[
  #text(weight: "bold", fill: colors.primary)[Summary]
  #v(4pt)
  We recommend replacing our US search vendor with a self-hosted European search service in Belgium, starting with a 3-day side-by-side test next week.

  This clears our Q4 European data residency requirement, cuts response times by three times, and lowers monthly spend from 1,800 EUR to 520 EUR while keeping instant fallback active.
]

#section-head[1. Why we need this]
- Customer contracts currently cross into US servers during indexing, blocking Q4 compliance sign-off.
- Query latency averages 420 ms on large contracts, slowing daily reviews for analysts.
- Self-hosting eliminates per-query vendor overages and keeps monthly costs predictable.

#section-head[2. Options compared]
#table(
  columns: (1.5fr, 0.9fr, 1.1fr, 1.3fr),
  inset: (x: 9pt, y: 7pt),
  stroke: 0.6pt + colors.border,
  fill: (x, y) => if y == 0 { colors.panel } else if y == 1 { colors.success-surface } else { colors.canvas },
  [*Option*], [*Monthly cost*], [*Compliance*], [*Main trade-off*],
  [*Self-host in Belgium (Recommended)*], [*520 EUR*], status-pill("EU ready"), [~2 hours/month upkeep],
  [Managed EU vendor tier], [2,400 EUR], status-pill("EU ready"), [Higher recurring spend],
  [Keep current US vendor], [1,800 EUR], status-pill("Blocked", bg: colors.error-surface, fg: colors.error), [Fails Q4 audit],
)

#section-head[3. Main risk and rollout]
- *Relevance drift*: mitigated by replaying 10,000 real queries and running side by side for three days.
- *Operational ownership*: engineering covers monthly patches and automated daily snapshots (~2 hours/month).

#section-head[4. Technical details]
#table(
  columns: (1.1fr, 1.5fr, 1.8fr),
  inset: (x: 9pt, y: 7pt),
  stroke: 0.6pt + colors.border,
  fill: (x, y) => if y == 0 { colors.panel } else if calc.rem(y, 2) == 0 { colors.panel } else { colors.canvas },
  [*Item*], [*Value*], [*Notes*],
  [Service], [search-gateway], [Cloud Run in europe-west1 (Belgium)],
  [Engine], [Qdrant 1.13], [Staging target (pending final benchmark check)],
  [Switch], [SEARCH_BACKEND=eu_qdrant], [Instant fallback via SEARCH_FALLBACK=legacy],
)

#v(8pt)
#text(size: 9pt, fill: colors.muted)[*External sources:* #link("https://qdrant.tech/documentation/")[Qdrant Documentation]  |  #link("https://cloud.google.com/run/docs/locations")[Cloud Run EU Regions]]
