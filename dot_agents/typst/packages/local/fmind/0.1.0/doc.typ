// Fmind light document brief and ADR theme for Typst (pure standard library).
// Calibrated editorial layout: top blue bar, title/lead banner, optional DRAFT pill,
// summary card, clean section headings, and subtle page numbers. Colors match DESIGN.md via fmind.typ.

#import "fmind.typ": *

#let _doc-resolve-draft(draft) = {
  if draft != auto { return draft }
  let raw = sys.inputs.at("draft", default: none)
  if raw == none { return false }
  lower(str(raw)) in ("1", "true", "yes")
}

#let _doc-draft-pill(size: 9pt, inset: (x: 8pt, y: 2.5pt)) = box(
  fill: colors.warning-surface,
  radius: 999pt,
  inset: inset,
  text(size: size, weight: "bold", fill: colors.warning)[DRAFT],
)

#let fmind-brief(
  title: "",
  subtitle: none,
  header-label: none,
  context-label: "",
  date: "",
  paper: "a4",
  margin: (x: 20mm, top: 20mm, bottom: 20mm),
  draft: auto,
  code-theme: none,
  body,
) = {
  let is-draft = _doc-resolve-draft(draft)
  let running-header = if header-label != none { header-label } else { title }
  let footer-parts = (context-label, date).filter(s => s != "")
  let footer-left = if footer-parts.len() > 0 { footer-parts.join("  |  ") } else { "" }

  set document(title: title)
  set page(
    paper: paper,
    margin: margin,
    fill: colors.canvas,
    background: place(top + left, rect(width: 100%, height: 5pt, fill: colors.primary)),
    header: context {
      if counter(page).get().first() > 1 {
        grid(
          columns: (1fr, auto),
          align: (left + horizon, right + horizon),
          text(size: 9pt, fill: colors.muted, running-header),
          if is-draft { _doc-draft-pill(size: 8.5pt, inset: (x: 8pt, y: 2.5pt)) },
        )
      }
    },
    footer: context {
      let p = counter(page).get().first()
      let total = counter(page).final().first()
      grid(
        columns: (1fr, auto),
        align: (left + horizon, right + horizon),
        text(size: 9pt, fill: colors.muted, footer-left), text(size: 9pt, fill: colors.muted)[#p / #total],
      )
    },
  )
  set text(font: sans-font, size: 10.5pt, fill: colors.foreground)
  set par(leading: 0.72em, spacing: 0.95em)
  set raw(theme: code-theme)
  show raw: set text(font: mono-fonts)
  show raw.where(block: false): set text(font: mono-fonts, size: 0.92em, fill: colors.primary)
  show raw.where(block: true): it => block(
    width: 100%,
    fill: colors.panel,
    radius: 8pt,
    inset: 10pt,
    text(font: mono-fonts, size: 9.2pt, fill: colors.foreground, it),
  )
  show link: set text(fill: colors.primary, weight: "semibold")
  show heading: set text(font: sans-font, weight: "bold", fill: colors.primary)
  show heading.where(level: 1): it => {
    v(12pt, weak: true)
    text(size: 13.5pt, weight: "bold", fill: colors.primary, it.body)
    v(4pt)
  }
  show heading.where(level: 2): it => {
    v(8pt, weak: true)
    text(size: 11.5pt, weight: "bold", fill: colors.primary, it.body)
    v(3pt)
  }
  set table(
    inset: (x: 9pt, y: 7pt),
    stroke: 0.6pt + colors.border,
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
        text(size: 21pt, weight: "bold", fill: colors.primary, title),
        if subtitle != none { text(size: 11.5pt, fill: colors.muted, subtitle) },
      ),
      if is-draft { _doc-draft-pill(size: 9.5pt, inset: (x: 10pt, y: 3.5pt)) },
    )
    v(12pt)
  }

  body
}

#let section-head(label) = {
  v(14pt)
  text(size: 13.5pt, weight: "bold", fill: colors.primary, label)
  v(4pt)
}

#let summary-box(title: "Summary", body) = box(
  width: 100%,
  fill: colors.selection,
  stroke: (left: 4pt + colors.primary),
  radius: (right: 10pt),
  inset: (x: 15pt, y: 12pt),
  [
    #if title != none {
      text(weight: "bold", fill: colors.primary, title)
      v(4pt)
    }
    #body
  ],
)

#let status-pill(label, role: "success", bg: auto, fg: auto) = {
  let styles = (
    success: (bg: colors.success-surface, fg: colors.success),
    selection: (bg: colors.selection, fg: colors.primary),
    warning: (bg: colors.warning-surface, fg: colors.warning),
    error: (bg: colors.error-surface, fg: colors.error),
    panel: (bg: colors.panel, fg: colors.muted),
  ).at(role, default: (bg: colors.success-surface, fg: colors.success))
  box(
    fill: if bg == auto { styles.bg } else { bg },
    radius: 999pt,
    inset: (x: 8pt, y: 2.5pt),
    text(size: 9pt, weight: "semibold", fill: if fg == auto { styles.fg } else { fg }, label),
  )
}

#let doc-sources(label: "External sources:", body) = {
  v(8pt)
  text(size: 9pt, fill: colors.muted)[*#label* #body]
}
