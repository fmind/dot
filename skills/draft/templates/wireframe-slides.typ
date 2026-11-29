// Near-final /draft slide starter built on fmind-slides.typ.
// Flip `draft: true` to `draft: false` and replace `capture-slot(...)` with live captures when moving to /write.
#import "fmind-slides.typ": *

#show: fmind-deck.with(
  title: "European Search",
  date: "Nov 2026",
  draft: true,
)

#cover-slide(
  title: "Adopt European Search",
  subtitle: "Three times faster queries with full EU residency and lower recurring spend.",
  meta: "Engineering Review  |  Nov 2026",
  note: "Public context: executive review draft. Verify final billing quote and staging replay report links before final publication.",
)

#slide(
  title: "Expected impact",
  takeaway: [Self-hosting in Belgium clears compliance and cuts monthly spend by *71%*.],
  source: [Source: Internal 10,000-query staging replay (preliminary).],
  note: "Speaker note: preliminary figures from internal 10,000-query staging replay. Confirm current vendor invoice and EU compliance review date before finalizing.",
)[
  #grid(
    columns: (1fr, 1fr, 1fr),
    column-gutter: 20pt,
    tonal-card("Monthly spend", "-71%", "Drops from 1,800 to 520 EUR", role: "success"),
    tonal-card("Median speed", "3x faster", "140 ms down from 420 ms", role: "selection"),
    tonal-card("Data residency", "100% EU", "Contracts stay in Belgium", role: "panel"),
  )
]

#slide(
  title: "Rollout and ask",
  takeaway: [Approve a *3-day shadow run* starting Monday with instant fallback active.],
  note: "Speaker note: shadow run compares search rankings side by side with zero user impact. Replace dashboard placeholder with live staging capture before presenting.",
)[
  #stack(
    spacing: 16pt,
    grid(
      columns: (1.15fr, 1fr),
      column-gutter: 24pt,
      align: horizon,
      [
        #subhead[Next steps:]
        - **Shadow run:** run both engines Monday to Wednesday with zero user impact.
        - **Cutover gate:** verify relevance parity and latency before Friday traffic.
        - **Upkeep:** assign two hours per month for routine upgrades and backups.
      ],
      capture-slot(142pt, "[Screenshot: live staging dashboard]"),
    ),
    callout(role: "warning", title: "Key risk and safeguard:")[
      Relevance drift during cutover is mitigated by a 3-day shadow comparison and instant switchback.
    ],
  )
]
