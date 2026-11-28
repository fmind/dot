// Near-final branded /draft slide starter: top blue bar, short bold blue titles + 1-line lead,
// clean DRAFT badge top-right on every slide (including Slide 1), clean footers, pastel visual variety,
// dashed placeholders strictly for external captures, and public source traceability in speaker notes.
#import "fmind.typ": *

#set page(
  width: 960pt,
  height: 540pt,
  margin: (x: 56pt, top: 38pt, bottom: 38pt),
  fill: colors.canvas,
  background: place(top + left, rect(width: 100%, height: 7pt, fill: colors.primary)),
)
#set text(font: sans-font, size: 16.5pt, fill: colors.foreground)
#set par(leading: 0.62em, spacing: 0.78em)
#show link: set text(fill: colors.primary, weight: "semibold")

#let draft-pill() = box(
  fill: colors.warning-surface,
  radius: 999pt,
  inset: (x: 12pt, y: 4pt),
  text(size: 11pt, weight: "bold", fill: colors.warning)[DRAFT],
)

#let draft-note(note) = context [#metadata((page: here().page(), note: note)) <fmind-speaker-note>]

#let capture-slot(height, label) = box(
  width: 100%,
  height: height,
  fill: colors.panel,
  stroke: (paint: colors.border, thickness: 1.4pt, dash: (6pt, 4pt)),
  radius: 14pt,
  align(center + horizon, text(size: 14.5pt, weight: "semibold", fill: colors.muted, label)),
)

#let subhead(body) = text(size: 16pt, weight: "bold", fill: colors.primary, body)

#let pastel-card(label, value, detail, bg: colors.selection, fg: colors.primary, height: 176pt) = box(
  width: 100%,
  height: height,
  fill: bg,
  radius: 18pt,
  inset: (x: 22pt, y: 20pt),
  align(center + horizon, stack(
    spacing: 11pt,
    text(size: 20pt, weight: "bold", fill: fg, label),
    if value != none { text(size: 36pt, weight: "bold", fill: fg, value) },
    text(size: 16pt, fill: colors.foreground, detail),
  )),
)

#let risk-box(title, body) = box(
  width: 100%,
  fill: colors.warning-surface,
  stroke: (left: 4.5pt + colors.warning),
  radius: (right: 12pt),
  inset: (x: 18pt, y: 13pt),
  stack(
    spacing: 7pt,
    text(size: 14.5pt, weight: "bold", fill: colors.warning, title),
    text(size: 14.5pt, fill: colors.foreground, body),
  ),
)

#let draft-cover(title, subtitle, meta, note: none) = {
  grid(
    rows: (auto, 1fr, auto),
    row-gutter: 18pt,
    align(right, draft-pill()),
    align(left + horizon)[
      #box(width: 100%, stroke: (left: 5pt + colors.primary), inset: (left: 26pt, y: 8pt))[
        #block(width: 760pt)[
          #set par(leading: 0.45em)
          #text(size: 42pt, weight: "bold", fill: colors.primary, title)
          #v(16pt)
          #par(leading: 0.6em)[#text(size: 19pt, fill: colors.foreground, subtitle)]
        ]
      ]
    ],
    text(size: 13pt, fill: colors.muted, meta),
  )
  if note != none { draft-note(note) }
}

#let draft-slide(num, total, deck-label, title, lead: none, source: none, note: none, body) = {
  pagebreak(weak: true)
  grid(
    rows: (auto, 1fr, auto, auto),
    row-gutter: 14pt,
    grid(
      columns: (1fr, auto),
      align: (left + top, right + top),
      column-gutter: 16pt,
      stack(
        spacing: 10pt,
        text(size: 29pt, weight: "bold", fill: colors.primary, title),
        if lead != none { text(size: 15.5pt, fill: colors.muted, lead) },
      ),
      draft-pill(),
    ),
    align(left + horizon, body),
    if source != none {
      pad(bottom: 10pt, text(size: 12pt, style: "italic", fill: colors.muted, source))
    } else {
      none
    },
    grid(
      columns: (1fr, auto),
      text(size: 11.5pt, fill: colors.muted, deck-label),
      text(size: 11.5pt, fill: colors.muted)[#num / #total],
    ),
  )
  if note != none { draft-note(note) }
}

#draft-cover(
  "Adopt European Search",
  "Three times faster queries with full EU residency and lower recurring spend.",
  "Engineering Review  |  Nov 2026",
  note: "Public context: executive review draft. Verify final billing quote and staging replay report links before final publication.",
)

#draft-slide(
  2,
  3,
  "European Search  |  Nov 2026",
  "Expected impact",
  lead: [Self-hosting in Belgium clears compliance and cuts monthly spend by *71%*.],
  source: [Source: Internal 10,000-query staging replay (preliminary).],
  note: "Speaker note: preliminary figures from internal 10,000-query staging replay. Confirm current vendor invoice and EU compliance review date before finalizing.",
)[
  #grid(
    columns: (1fr, 1fr, 1fr),
    column-gutter: 20pt,
    pastel-card("Monthly spend", "-71%", "Drops from 1,800 to 520 EUR", bg: colors.success-surface, fg: colors.success),
    pastel-card("Median speed", "3x faster", "140 ms down from 420 ms", bg: colors.selection, fg: colors.primary),
    pastel-card("Data residency", "100% EU", "Contracts stay in Belgium", bg: colors.panel, fg: colors.foreground),
  )
]

#draft-slide(
  3,
  3,
  "European Search  |  Nov 2026",
  "Rollout & ask",
  lead: [Approve a *3-day shadow run* starting Monday with instant fallback active.],
  note: "Speaker note: shadow run compares search rankings side by side with zero user impact. Replace dashboard placeholder with live staging capture before presenting.",
)[
  #stack(
    spacing: 16pt,
    grid(
      columns: (1.15fr, 1fr),
      column-gutter: 24pt,
      align: horizon,
      [
        - Run both engines side by side Monday to Wednesday with zero user impact.
        - Verify relevance parity and latency before routing live traffic Friday.
        - Assign two hours per month for routine upgrades and backups.
      ],
      capture-slot(142pt, "[Screenshot: live staging dashboard]"),
    ),
    risk-box(
      "Key risk and safeguard",
      "Relevance drift during cutover is mitigated by a 3-day shadow comparison and instant switchback.",
    ),
  )
]
