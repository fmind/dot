// Fmind light presentation and chart theme for Typst (pure standard library).
// Soft-pastel editorial style: top blue accent bar, bold blue titles, soft tonal cards without heavy borders,
// and verification caveats placed quietly at the bottom. Colors and typography match DESIGN.md via fmind.typ.

#import "fmind.typ": *

#let _plain-text(it) = {
  if it == none { return "" }
  if type(it) == str { return it }
  if type(it) != content { return str(it) }
  let f = it.func()
  if f == metadata { return "" }
  if f == smartquote { return "'" }
  if it == [ ] or f == parbreak or f == linebreak or f == h or f == v { return " " }
  if f == terms.item { return _plain-text(it.term) + " " + _plain-text(it.description) }
  if it.has("text") { return str(it.text) }
  if it.has("child") { return _plain-text(it.child) }
  if it.has("body") { return _plain-text(it.body) }
  if it.has("children") {
    let sep = if f in (grid, stack, table, list, enum, terms) { " " } else { "" }
    return it.children.map(_plain-text).join(sep)
  }
  ""
}

#let _word-count(it) = (
  _plain-text(it).trim().split(regex("\\s+")).filter(w => w.contains(regex("[\\p{L}\\p{N}]"))).len()
)

#let _draft-state = state("fmind-draft", false)

#let _slides-resolve-draft(draft) = {
  if draft != auto { return draft }
  let raw = sys.inputs.at("draft", default: none)
  if raw == none { return false }
  lower(str(raw)) in ("1", "true", "yes")
}

#let fmind-deck(title: "", context-label: "", date: "", draft: auto, body) = {
  let is-draft = _slides-resolve-draft(draft)
  _draft-state.update(is-draft)
  set document(title: title)
  set page(
    width: 960pt,
    height: 540pt,
    margin: (x: 56pt, top: 38pt, bottom: 38pt),
    fill: colors.canvas,
    background: place(top + left, rect(width: 100%, height: 7pt, fill: colors.primary)),
    footer-descent: 10pt,
    footer: context {
      let p = counter(page).get().first()
      let total = counter(page).final().first()
      if p > 1 {
        set text(font: sans-font, size: 11.5pt, fill: colors.muted)
        let left-meta = (title, context-label, date).filter(s => s != "").join("  |  ")
        grid(
          columns: (1fr, auto),
          align: (left + horizon, right + horizon),
          column-gutter: 14pt,
          left-meta, [#p / #total],
        )
      }
    },
  )
  set text(font: sans-font, size: 16pt, fill: colors.foreground)
  set par(leading: 0.62em, spacing: 0.75em)
  set raw(theme: none)
  show raw: set text(font: mono-fonts)
  show raw.where(block: false): it => text(font: mono-fonts, size: 0.88em, fill: colors.primary, weight: "semibold", it)
  show link: set text(fill: colors.primary, weight: "semibold")
  if is-draft [
    #metadata(true) <fmind-draft-mode>
  ]
  body
  if title != "" or context-label != "" or date != "" [
    #metadata((title: title, context_label: context-label, date: date)) <fmind-deck-meta>
  ]
}

#let pill(role: "selection", body) = {
  let styles = (
    primary: (bg: colors.primary, fg: colors.canvas),
    selection: (bg: colors.selection, fg: colors.primary),
    success: (bg: colors.success, fg: colors.canvas),
    success-surface: (bg: colors.success-surface, fg: colors.success),
    warning: (bg: colors.warning, fg: colors.canvas),
    warning-surface: (bg: colors.warning-surface, fg: colors.warning),
    error: (bg: colors.error, fg: colors.canvas),
    error-surface: (bg: colors.error-surface, fg: colors.error),
    information: (bg: colors.information, fg: colors.canvas),
    type: (bg: colors.type, fg: colors.canvas),
    muted: (bg: colors.panel, fg: colors.muted),
  ).at(role, default: (bg: colors.selection, fg: colors.primary))
  box(
    fill: styles.bg,
    radius: 999pt,
    inset: (x: 12pt, y: 4pt),
    text(font: sans-font, size: 11pt, weight: "semibold", fill: styles.fg, body),
  )
}

// Per-slide speaker note (string) extracted via `typst eval` when generating .pptx / Google Slides.
#let speaker-note(note) = {
  assert(type(note) == str, message: "speaker-note expects a plain string")
  context [#metadata((page: here().page(), note: note)) <fmind-speaker-note>]
}

#let cover-slide(
  kicker: none,
  status-pill: none,
  draft: auto,
  title: "",
  subtitle: "",
  meta: "",
  note: none,
) = {
  set page(
    margin: (x: 60pt, top: 44pt, bottom: 44pt),
    fill: colors.canvas,
    background: place(top + left, rect(width: 100%, height: 7pt, fill: colors.primary)),
    footer: none,
  )
  grid(
    rows: (auto, 1fr, auto),
    row-gutter: 18pt,
    grid(
      columns: (1fr, auto),
      align: (left + horizon, right + horizon),
      if kicker != none { pill(role: "selection", kicker) } else { none },
      context {
        let is-draft = if draft == auto { _draft-state.get() } else { draft }
        let right-pill = if status-pill != none { status-pill } else if is-draft { "DRAFT" } else { none }
        if right-pill != none { pill(role: "warning-surface", right-pill) }
      },
    ),
    align(left + horizon)[
      #box(width: 100%, stroke: (left: 5pt + colors.primary), inset: (left: 26pt, y: 8pt))[
        #block(width: 760pt)[
          #set par(leading: 0.45em)
          #text(font: sans-font, size: 42pt, weight: "bold", fill: colors.primary, title)
          #v(18pt)
          #par(leading: 0.62em)[#text(
            font: sans-font,
            size: 19pt,
            weight: "regular",
            fill: colors.foreground,
            subtitle,
          )]
        ]
      ]
    ],
    text(font: sans-font, size: 13pt, fill: colors.muted, meta),
  )
  context [#metadata((
    page: here().page(),
    title: title,
    words: _word-count([#kicker #status-pill #title #subtitle #meta]),
  )) <fmind-slide-words>]
  if note != none { speaker-note(note) }
}

#let slide(
  kicker: none,
  title: "",
  takeaway: none,
  source: none,
  footer-note: none,
  draft: auto,
  note: none,
  appendix: false,
  body,
) = {
  pagebreak(weak: true)
  let bottom-items = ()
  if source != none {
    bottom-items.push(text(font: sans-font, size: 12pt, style: "italic", fill: colors.muted, source))
  }
  if footer-note != none {
    bottom-items.push(text(font: sans-font, size: 12.5pt, fill: colors.muted, footer-note))
  }
  let bottom-note = if bottom-items.len() > 0 {
    pad(bottom: if source != none { 12pt } else { 8pt }, stack(spacing: 4pt, ..bottom-items))
  } else {
    none
  }
  grid(
    rows: (auto, 1fr, auto),
    row-gutter: 20pt,
    grid(
      columns: (1fr, auto),
      align: (left + top, right + top),
      column-gutter: 16pt,
      [
        #if kicker != none {
          pill(role: "selection", kicker)
          v(6pt)
        }
        #text(font: sans-font, size: 29pt, weight: "bold", fill: colors.primary, title)
        #if takeaway != none {
          v(5pt)
          text(font: sans-font, size: 15pt, weight: "regular", fill: colors.muted, takeaway)
        }
      ],
      context {
        let is-draft = if draft == auto { _draft-state.get() } else { draft }
        if is-draft { pill(role: "warning-surface", "DRAFT") }
      },
    ),
    align(left + horizon, body),
    bottom-note,
  )
  context [#metadata((
    page: here().page(),
    title: title,
    words: _word-count([#kicker #title #takeaway #source #footer-note #body]),
    appendix: appendix,
  )) <fmind-slide-words>]
  if note != none { speaker-note(note) }
}

// Bold subsection lead above bullets placed under a diagram or visual.
#let subhead(body) = text(size: 16pt, weight: "bold", fill: colors.primary, body)

// Dashed placeholder reserved strictly for external captures (screenshots, live demos) during /draft.
#let capture-slot(height, label) = box(
  width: 100%,
  height: height,
  fill: colors.panel,
  stroke: (paint: colors.border, thickness: 1.4pt, dash: (6pt, 4pt)),
  radius: 14pt,
  align(center + horizon, text(size: 14.5pt, weight: "semibold", fill: colors.muted, label)),
)

// Soft pastel tonal metric card (colorful surface, zero heavy borders).
#let tonal-card(label, value, detail, role: "selection", height: 176pt) = {
  let cfg = (
    selection: (bg: colors.selection, fg: colors.primary),
    primary: (bg: colors.selection, fg: colors.primary),
    success: (bg: colors.success-surface, fg: colors.success),
    warning: (bg: colors.warning-surface, fg: colors.warning),
    error: (bg: colors.error-surface, fg: colors.error),
    panel: (bg: colors.panel, fg: colors.foreground),
    information: (bg: colors.panel, fg: colors.information),
  ).at(role, default: (bg: colors.selection, fg: colors.primary))
  box(
    width: 100%,
    height: height,
    fill: cfg.bg,
    radius: 18pt,
    inset: (x: 24pt, y: 22pt),
    align(left + top, stack(
      spacing: 0pt,
      text(size: 15.5pt, weight: "bold", fill: cfg.fg, label),
      v(12pt),
      text(font: sans-font, size: 40pt, weight: "bold", fill: cfg.fg, value),
      v(12pt),
      text(size: 14.5pt, fill: colors.foreground, detail),
    )),
  )
}

// Soft tonal rollout step tile (no heavy border strokes).
#let step-tile(num, title, detail, role: "panel", height: 162pt) = {
  let cfg = (
    panel: (bg: colors.panel, badge: colors.primary),
    selection: (bg: colors.selection, badge: colors.primary),
    success: (bg: colors.success-surface, badge: colors.success),
  ).at(role, default: (bg: colors.panel, badge: colors.primary))
  box(
    width: 100%,
    height: height,
    fill: cfg.bg,
    radius: 18pt,
    inset: (x: 22pt, y: 20pt),
    align(left + top, stack(
      spacing: 0pt,
      box(fill: cfg.badge, radius: 999pt, inset: (x: 10pt, y: 3pt), text(
        size: 11.5pt,
        weight: "bold",
        fill: colors.canvas,
      )[Step #num]),
      v(14pt),
      text(size: 19pt, weight: "bold", fill: colors.foreground, title),
      v(10pt),
      text(size: 14pt, fill: colors.muted, detail),
    )),
  )
}

// Legacy alias kept compatible with existing figure cards while using the calm tonal style.
#let kpi-card(value, label, sublabel, role: "primary", height: auto) = tonal-card(
  label,
  value,
  sublabel,
  role: role,
  height: height,
)

#let card(
  title: none,
  badge: none,
  badge-role: "selection",
  fill: colors.panel,
  stroke: none,
  inset: 18pt,
  height: auto,
  body,
) = box(
  width: 100%,
  height: height,
  fill: fill,
  stroke: stroke,
  radius: 16pt,
  inset: inset,
  align(left + top, {
    if title != none {
      grid(
        columns: (1fr, auto),
        align: (left + horizon, right + horizon),
        column-gutter: 8pt,
        text(font: sans-font, size: 20pt, weight: "bold", fill: colors.foreground, title),
        if badge != none { pill(role: badge-role, badge) },
      )
      v(9pt)
    }
    set text(size: 15.5pt, fill: colors.foreground)
    body
  }),
)

#let callout(role: "selection", title: none, body) = {
  let cfg = (
    selection: (bg: colors.selection, border: colors.primary, title-fg: colors.primary),
    success: (bg: colors.success-surface, border: colors.success, title-fg: colors.success),
    warning: (bg: colors.warning-surface, border: colors.warning, title-fg: colors.warning),
    error: (bg: colors.error-surface, border: colors.error, title-fg: colors.error),
    panel: (bg: colors.panel, border: colors.border, title-fg: colors.foreground),
  ).at(role, default: (bg: colors.selection, border: colors.primary, title-fg: colors.primary))
  box(
    width: 100%,
    fill: cfg.bg,
    stroke: (left: 4.5pt + cfg.border),
    radius: (right: 12pt),
    inset: (x: 18pt, y: 13pt),
    {
      if title != none {
        text(size: 15pt, weight: "bold", fill: cfg.title-fg, title)
        h(6pt)
      }
      set text(size: 15pt, fill: colors.foreground)
      body
    },
  )
}

// Pure-Typst comparative chart and step helpers.

#let bar-panel(title, subtitle, rows, width: 100%, height: auto) = box(
  width: width,
  height: height,
  fill: colors.panel,
  radius: 16pt,
  inset: (x: 20pt, y: 16pt),
  stack(
    spacing: 8pt,
    stack(
      spacing: 4pt,
      text(size: 16pt, weight: "bold", fill: colors.foreground, title),
      text(size: 12.5pt, fill: colors.muted, subtitle),
    ),
    v(4pt),
    ..rows,
  ),
)

#let stacked-bar-row(
  label,
  segments,
  val-text,
  label-weight: "semibold",
  val-color: colors.foreground,
  left-width: 112pt,
  right-width: 112pt,
) = grid(
  columns: (left-width, 1fr, right-width),
  column-gutter: 10pt,
  align: (left + horizon, left + horizon, right + horizon),
  text(size: 13.5pt, weight: label-weight, fill: colors.foreground, label),
  box(
    width: 100%,
    height: 18pt,
    radius: 8pt,
    fill: colors.canvas,
    clip: true,
    stack(dir: ltr, spacing: 0pt, ..segments.map(((pct, col)) => rect(width: pct * 1%, height: 18pt, fill: col))),
  ),
  text(size: 13pt, weight: "bold", fill: val-color, val-text),
)

#let broken-bar-row(
  label,
  pct,
  fill-col,
  val-text,
  label-weight: "semibold",
  val-color: colors.foreground,
  broken: false,
  left-width: 108pt,
  right-width: 136pt,
) = grid(
  columns: (left-width, 1fr, right-width),
  column-gutter: 8pt,
  align: (left + horizon, left + horizon, right + horizon),
  text(size: 13.5pt, weight: label-weight, fill: colors.foreground, label),
  box(
    width: 100%,
    height: 18pt,
    radius: 8pt,
    fill: colors.canvas,
    clip: true,
    {
      if pct > 0 {
        box(
          width: pct * 1%,
          height: 18pt,
          fill: fill-col,
          {
            if broken {
              place(right + horizon, dx: -10pt, rect(width: 4pt, height: 22pt, fill: colors.canvas))
              place(right + horizon, dx: -16pt, rect(width: 4pt, height: 22pt, fill: colors.canvas))
            }
          },
        )
      }
    },
  ),
  text(size: 13pt, weight: "bold", fill: val-color, val-text),
)

#let step-card(
  num,
  title,
  desc,
  fill: colors.panel,
  stroke: none,
  badge-bg: colors.primary,
  badge-fg: colors.canvas,
  width: 248pt,
  height: 150pt,
) = box(
  width: width,
  height: height,
  fill: fill,
  stroke: stroke,
  radius: 16pt,
  inset: 18pt,
  align(left, stack(
    spacing: 10pt,
    grid(
      columns: (auto, 1fr),
      column-gutter: 10pt,
      align: (left + horizon, left + horizon),
      circle(radius: 14pt, fill: badge-bg, align(center + horizon, text(
        size: 13.5pt,
        weight: "bold",
        fill: badge-fg,
        str(num),
      ))),
      text(size: 16.5pt, weight: "bold", fill: colors.foreground, title),
    ),
    text(size: 14pt, fill: colors.muted, desc),
  )),
)

#let flow-arrow(step: none, caption: none, length: 34pt, dir: ltr, ..args) = {
  assert(dir in (ltr, rtl, ttb, btt), message: "Unknown flow-arrow dir: " + repr(dir))
  let label = if caption != none { caption } else if args.pos().len() > 0 { args.pos().at(0) } else { none }
  let shaft = if dir in (ltr, rtl) {
    align(horizon, line(length: length, stroke: 2pt + colors.primary))
  } else {
    align(center, line(angle: 90deg, length: length, stroke: 2pt + colors.primary))
  }
  let head = if dir == ltr {
    align(horizon, polygon(fill: colors.primary, (0pt, 0pt), (8pt, 4.5pt), (0pt, 9pt)))
  } else if dir == rtl {
    align(horizon, polygon(fill: colors.primary, (8pt, 0pt), (0pt, 4.5pt), (8pt, 9pt)))
  } else if dir == ttb {
    align(center, polygon(fill: colors.primary, (0pt, 0pt), (9pt, 0pt), (4.5pt, 8pt)))
  } else {
    align(center, polygon(fill: colors.primary, (4.5pt, 0pt), (9pt, 8pt), (0pt, 8pt)))
  }
  let arrow = if dir == ltr {
    stack(dir: ltr, spacing: 0pt, shaft, head)
  } else if dir == rtl {
    stack(dir: ltr, spacing: 0pt, head, shaft)
  } else if dir == ttb {
    stack(dir: ttb, spacing: 0pt, shaft, head)
  } else {
    stack(dir: ttb, spacing: 0pt, head, shaft)
  }
  align(
    center + horizon,
    stack(
      spacing: 6pt,
      if step != none { pill(role: "primary", str(step)) },
      arrow,
      if label != none { text(size: 12pt, weight: "semibold", fill: colors.primary, label) },
    ),
  )
}

// Inline highlight pill for decisive numbers or asks without prose backticks.
#let hl(body, role: "warning-surface") = {
  let styles = (
    warning-surface: (bg: colors.warning-surface, fg: colors.foreground),
    selection: (bg: colors.selection, fg: colors.primary),
    success-surface: (bg: colors.success-surface, fg: colors.success),
    error-surface: (bg: colors.error-surface, fg: colors.error),
  ).at(role, default: (bg: colors.warning-surface, fg: colors.foreground))
  box(
    fill: styles.bg,
    radius: 6pt,
    inset: (x: 6pt, y: 2pt),
    outset: (y: 1.5pt),
    text(font: sans-font, weight: "semibold", fill: styles.fg, body),
  )
}

// Side-by-side two-card comparison helper with semantic contrast.
#let split-cards(
  left-title,
  left-body,
  right-title,
  right-body,
  left-badge: none,
  right-badge: "Recommended",
  height: 220pt,
) = grid(
  columns: (1fr, 1fr),
  column-gutter: 18pt,
  card(title: left-title, badge: left-badge, badge-role: "muted", fill: colors.panel, height: height, left-body),
  card(
    title: right-title,
    badge: right-badge,
    badge-role: "primary",
    fill: colors.selection,
    height: height,
    right-body,
  ),
)

// Fixed-width page wrapper for standalone PNG/SVG visual cards.
#let brand-card(width: 640pt, margin: 16pt, fill: colors.canvas, body) = {
  set page(width: width, height: auto, margin: margin, fill: fill)
  set text(font: sans-font, size: 15pt, fill: colors.foreground)
  set par(leading: 0.55em, spacing: 0.7em)
  set raw(theme: none)
  show raw: set text(font: mono-fonts)
  show raw.where(block: false): it => text(font: mono-fonts, size: 0.88em, fill: colors.primary, weight: "semibold", it)
  show link: set text(fill: colors.primary, weight: "semibold")
  body
}
