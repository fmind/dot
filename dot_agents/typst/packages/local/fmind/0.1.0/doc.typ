// Fmind light document brief and ADR theme for Typst (pure standard library).
// Calibrated editorial layout: top accent bar, title/lead banner, optional DRAFT pill,
// summary card, clean section headings, and subtle page numbers. Pass `palette: "neutral"` or
// a color dict to override DESIGN.md brand tokens from fmind.typ for client documents.

#import "fmind.typ": colors, mono-fonts, sans-font
#import "_common.typ": draft-pill, palette-state, resolve-draft, resolve-palette

#let fmind-brief(
  title: "",
  subtitle: none,
  header-label: none,
  context-label: "",
  date: "",
  paper: "a4",
  margin: (x: 20mm, top: 20mm, bottom: 20mm),
  draft: auto,
  palette: none,
  code-theme: none,
  body,
) = {
  let is-draft = resolve-draft(draft)
  let pal = resolve-palette(palette)
  palette-state.update(pal)
  let running-header = if header-label != none { header-label } else { title }
  let footer-parts = (context-label, date).filter(s => s != "")
  let footer-left = if footer-parts.len() > 0 { footer-parts.join("  |  ") } else { "" }

  set document(title: title)
  set page(
    paper: paper,
    margin: margin,
    fill: pal.canvas,
    background: place(top + left, rect(width: 100%, height: 5pt, fill: pal.primary)),
    header: context {
      if counter(page).get().first() > 1 {
        grid(
          columns: (1fr, auto),
          align: (left + horizon, right + horizon),
          text(size: 9pt, fill: pal.muted, running-header),
          if is-draft { draft-pill(size: 8.5pt, inset: (x: 8pt, y: 2.5pt)) },
        )
      }
    },
    footer: context {
      let p = counter(page).get().first()
      let total = counter(page).final().first()
      grid(
        columns: (1fr, auto),
        align: (left + horizon, right + horizon),
        text(size: 9pt, fill: pal.muted, footer-left), text(size: 9pt, fill: pal.muted)[#p / #total],
      )
    },
  )
  set text(font: sans-font, size: 10.5pt, fill: pal.foreground)
  set par(leading: 0.72em, spacing: 0.95em)
  set raw(theme: code-theme)
  show raw: set text(font: mono-fonts)
  show raw.where(block: false): set text(font: mono-fonts, size: 0.92em, fill: pal.primary)
  show raw.where(block: true): it => block(
    width: 100%,
    fill: pal.panel,
    radius: 8pt,
    inset: 10pt,
    text(font: mono-fonts, size: 9.2pt, fill: pal.foreground, it),
  )
  show link: set text(fill: pal.primary, weight: "semibold")
  show heading: set text(font: sans-font, weight: "bold", fill: pal.primary)
  show heading.where(level: 1): it => {
    v(12pt, weak: true)
    text(size: 13.5pt, weight: "bold", fill: pal.primary, it.body)
    v(4pt)
  }
  show heading.where(level: 2): it => {
    v(8pt, weak: true)
    text(size: 11.5pt, weight: "bold", fill: pal.primary, it.body)
    v(3pt)
  }
  set table(
    inset: (x: 9pt, y: 7pt),
    stroke: 0.6pt + pal.border,
  )

  if is-draft [
    #metadata(true) <fmind-draft-mode>
  ]
  if title != "" or context-label != "" or date != "" [
    #metadata((title: title, context_label: context-label, date: date)) <fmind-doc-meta>
  ]

  if title != "" {
    grid(
      columns: (1fr, auto),
      align: (left + top, right + top),
      column-gutter: 12pt,
      stack(
        spacing: 5pt,
        text(size: 21pt, weight: "bold", fill: pal.primary, title),
        if subtitle != none { text(size: 11.5pt, fill: pal.muted, subtitle) },
      ),
      if is-draft { draft-pill(size: 9.5pt, inset: (x: 10pt, y: 3.5pt)) },
    )
    v(12pt)
  }

  body
}

#let section-head(label) = context {
  v(14pt)
  text(size: 13.5pt, weight: "bold", fill: palette-state.get().primary, label)
  v(4pt)
}

#let summary-box(title: "Summary", body) = context {
  let c = palette-state.get()
  box(
    width: 100%,
    fill: c.selection,
    stroke: (left: 4pt + c.primary),
    radius: (right: 10pt),
    inset: (x: 15pt, y: 12pt),
    [
      #if title != none {
        text(weight: "bold", fill: c.primary, title)
        v(4pt)
      }
      #body
    ],
  )
}

#let status-pill(label, role: "success", bg: auto, fg: auto) = context {
  let c = palette-state.get()
  let styles = (
    success: (bg: c.success-surface, fg: c.success),
    selection: (bg: c.selection, fg: c.primary),
    warning: (bg: c.warning-surface, fg: c.warning),
    error: (bg: c.error-surface, fg: c.error),
    panel: (bg: c.panel, fg: c.muted),
  ).at(role, default: (bg: c.success-surface, fg: c.success))
  box(
    fill: if bg == auto { styles.bg } else { bg },
    radius: 999pt,
    inset: (x: 8pt, y: 2.5pt),
    text(size: 9pt, weight: "semibold", fill: if fg == auto { styles.fg } else { fg }, label),
  )
}

#let doc-sources(label: "External sources:", body) = context {
  v(8pt)
  text(size: 9pt, fill: palette-state.get().muted)[*#label* #body]
}
