// Standalone branded visual card (renders safely at width: 640pt for docs, slides, or web).
#import "@local/fmind:0.1.0": *

#show: brand-card.with(width: 640pt)

#stack(
  spacing: 12pt,
  context text(
    size: 18pt,
    weight: "bold",
    fill: active-palette().primary,
    [Batch ingestion cost drops #hl(role: "success-surface")[38%] after consolidation],
  ),
  grid(
    columns: (1fr, 1fr),
    column-gutter: 12pt,
    tonal-card("Annual spend", "$68k", "Down from $110k baseline", role: "success", height: auto),
    tonal-card("P95 latency", "42 ms", "Verified across 10k requests", role: "primary", height: auto),
  ),
  callout(role: "selection", title: "Next step:")[Approve vendor cutover before Thursday 17:00 CET.],
)
