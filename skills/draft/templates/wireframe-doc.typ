// Near-final /draft document and ADR starter built on @local/fmind:0.1.0; drop any section that does not help the reader.
#import "@local/fmind:0.1.0": *

#show: fmind-brief.with(
  title: "Move Document Search to Europe",
  subtitle: "Clear Q4 compliance while cutting recurring search costs by 71%.",
  header-label: "Architecture Proposal  |  European Document Search",
  context-label: "Prepared for Engineering Leadership",
  date: "Nov 2026",
  draft: true,
)

// Two plain big-picture paragraphs first; avoid dumping low-level mechanics in sentence 1.
#summary-box[
  We recommend replacing our US search vendor with a self-hosted European search service in Belgium, starting with a 3-day side-by-side test next week.

  This clears our Q4 European data residency requirement, cuts response times by three times, and lowers monthly spend from 1,800 EUR to 520 EUR while keeping instant fallback active.
]

= 1. Why we need this
- Customer contracts currently cross into US servers during indexing, blocking Q4 compliance sign-off.
- Query latency averages 420 ms on large contracts, slowing daily reviews for analysts.
- Self-hosting eliminates per-query vendor overages and keeps monthly costs predictable.

= 2. Options compared
#context {
  let c = active-palette()
  table(
    columns: (1.5fr, 0.9fr, 1.1fr, 1.3fr),
    fill: (x, y) => if y == 0 { c.panel } else if y == 1 { c.success-surface } else { c.canvas },
    [*Option*], [*Monthly cost*], [*Compliance*], [*Main trade-off*],
    [*Self-host in Belgium (Recommended)*], [*520 EUR*], status-pill("EU ready"), [\~2 hours/month upkeep],
    [Managed EU vendor tier], [2,400 EUR], status-pill("EU ready"), [Higher recurring spend],
    [Keep current US vendor], [1,800 EUR], status-pill("Blocked", role: "error"), [Fails Q4 audit],
  )
}

= 3. Main risk and rollout
- *Relevance drift*: mitigated by replaying 10,000 real queries and running side by side for three days.
- *Operational ownership*: engineering covers monthly patches and automated daily snapshots (\~2 hours/month).

= 4. Technical details
#context {
  let c = active-palette()
  table(
    columns: (1.1fr, 1.5fr, 1.8fr),
    fill: (x, y) => if y == 0 { c.panel } else if calc.rem(y, 2) == 0 { c.panel } else { c.canvas },
    [*Item*], [*Value*], [*Notes*],
    [Service], [search-gateway], [Cloud Run in europe-west1 (Belgium)],
    [Engine], [Qdrant 1.13], [Staging baseline verified on 10,000 replayed queries],
    [Switch], [SEARCH_BACKEND=eu_qdrant], [Instant fallback via SEARCH_FALLBACK=legacy],
  )
}

#doc-sources[
  #link("https://qdrant.tech/documentation/")[Qdrant Documentation] | #link("https://cloud.google.com/run/docs/locations")[Cloud Run EU Regions]
]
