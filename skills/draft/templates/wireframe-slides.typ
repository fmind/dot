// Near-final /draft slide starter built on @local/fmind:0.1.0.
// Flip `draft: true` to `draft: false` (or use `draft: auto` and omit `--input draft=true`) when moving to /write.
#import "@local/fmind:0.1.0": *

#show: fmind-deck.with(
  title: "European Search",
  date: "Nov 2026",
  draft: true,
)

#cover-slide(
  title: "Adopt European Search",
  subtitle: "Keep customer contracts in Europe with predictable recurring spend and instant fallback.",
  meta: "Engineering Review  |  Nov 2026",
  note: "Public context: executive review draft. Confirm EU compliance sign-off date and billing baseline before final publication.",
)

#slide(
  title: "Why change now",
  takeaway: [Replace US indexing with an *EU service* before Q4 sign-off.],
  source: [Source: Architecture review and vendor contract.],
  note: "Speaker note: avoid guessing ROI before the pilot. Confirm live latency and invoice baselines during the 3-day shadow run.",
)[
  #split-cards(
    "Today",
    [
      - *Cross-border data:* contracts route to US servers, blocking Q4 sign-off.
      - *Unpredictable spend:* query overages spike during reviews.
      - *Slow search:* analysts wait on large contracts.
    ],
    "With EU search",
    [
      - *Full EU residency:* indexing and storage stay in Belgium.
      - *Fixed capacity:* predictable monthly spend with zero overages.
      - *Reversible rollout:* instant switchback stays active.
    ],
    left-badge: "Current",
    right-badge: "Target",
  )
]

#slide(
  title: "Pilot and ask",
  takeaway: [Approve a *3-day shadow run* starting [DATE - TBC] to measure real baselines.],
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
        - *Shadow run:* replay live traffic across both engines with zero user impact.
        - *Cutover gate:* verify relevance parity, latency, and invoice baselines first.
        - *Upkeep:* assign monthly patches and automated daily snapshots.
      ],
      capture-slot(142pt, "[Screenshot: live staging dashboard]"),
    ),
    callout(role: "warning", title: "Key risk and safeguard:")[
      Relevance drift during cutover is mitigated by a 3-day shadow comparison and instant switchback.
    ],
  )
]
