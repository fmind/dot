// Starter deck (soft-pastel editorial style): top accent bar, short bold blue titles + 1-line lead,
// borderless tonal cards, clickable italic source above clean footers, prominent risk box, and speaker notes.
#import "fmind-slides.typ": *

#show: fmind-deck.with(
  title: "Q4 Compute Vendor Proposal",
  context-label: "Engineering",
  date: "Nov 14",
)

#cover-slide(
  title: "Approve Provider B",
  subtitle: [Saves #hl(role: "success-surface")[38%] annually with matching reliability before Friday's rate lock.],
  meta: "Engineering  |  Nov 14",
  note: "Open directly with the decision ask: approve signing Provider B before Friday 17:00 CET to lock Q4 pricing. Emphasize that no customer-facing APIs change.",
)

#slide(
  title: "Expected impact",
  takeaway: [Saves #hl[\$42k] yearly with zero downtime.],
  source: [Source: #link("https://fmind.dev/docs/shadow-replay")[14-day shadow replay].],
  note: "Annual baseline spend drops from $110k to $68k under committed capacity. Reliability telemetry matches 99.9% availability over shadow replay traffic.",
)[
  #grid(
    columns: (1fr, 1fr, 1fr),
    column-gutter: 20pt,
    tonal-card("Annual spend", "-38%", "$68k vs $110k", role: "success"),
    tonal-card("Reliability", "99.9%", "Zero drops", role: "selection"),
    tonal-card("Cutover", "2 weeks", "Zero downtime", role: "panel"),
  )
]

#slide(
  title: "Tail latency",
  takeaway: [Halves p99 failover latency under load.],
  source: [Source: #link("https://fmind.dev/docs/replay-benchmark")[10k replay benchmark].],
  note: "Provider A peaked at 96 ms under regional failover; Provider B held 42 ms due to colocated storage nodes. Provider C spiked to 410 ms under failover (broken axis).",
)[
  #bar-panel(
    "Response time",
    "Lower is better",
    (
      broken-bar-row("Provider B", 32, colors.primary, "42 ms", right-width: 110pt),
      broken-bar-row("Provider A", 74, colors.muted, "96 ms", right-width: 110pt),
      broken-bar-row("Provider C", 96, colors.warning, "410 ms", broken: true, right-width: 110pt),
    ),
  )
]

#slide(
  title: "Rollout",
  takeaway: [Three reversible stages with instant fallback.],
  note: "Step 1 executes legal terms by Nov 20. Step 2 mirrors 50% traffic with automated error budget halts. Step 3 retires Provider A once metrics hold for 7 days.",
)[
  #stack(
    spacing: 18pt,
    grid(
      columns: (1fr, 1fr, 1fr),
      column-gutter: 20pt,
      step-tile(1, "Sign", "Lock rate", role: "panel"),
      step-tile(2, "Shadow", "Auto halt", role: "selection"),
      step-tile(3, "Cut over", "Dec 1", role: "success"),
    ),
    callout(role: "warning", title: "Risk:")[Latency drift halted by shadow checks.],
  )
]
