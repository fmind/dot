// Fmind light presentation and chart theme for Typst (pure standard library).
// Soft-pastel editorial style: top accent bar, bold titles, soft tonal cards without heavy borders,
// and verification caveats placed quietly at the bottom. Pass `palette: "neutral"` or a color dict
// to override DESIGN.md brand tokens from fmind.typ for client decks.

#import "fmind.typ": colors, mono-fonts, sans-font
#import "_common.typ": (
  palette-state, plain-text as _plain-text, resolve-color, resolve-draft, resolve-palette, with-words as _with-words,
  word-count as _word-count,
)

#let _draft-state = state("fmind-draft", false)

#let fmind-deck(title: "", context-label: "", date: "", draft: auto, palette: none, body) = {
  let is-draft = resolve-draft(draft)
  let pal = resolve-palette(palette)
  _draft-state.update(is-draft)
  palette-state.update(pal)
  set document(title: title)
  set page(
    width: 960pt,
    height: 540pt,
    margin: (x: 56pt, top: 38pt, bottom: 38pt),
    fill: pal.canvas,
    background: place(top + left, rect(width: 100%, height: 7pt, fill: pal.primary)),
    footer-descent: 10pt,
    footer: context {
      let p = counter(page).get().first()
      let total = counter(page).final().first()
      if p > 1 {
        set text(font: sans-font, size: 11.5pt, fill: pal.muted)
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
  set text(font: sans-font, size: 16pt, fill: pal.foreground)
  set par(leading: 0.62em, spacing: 0.75em)
  set raw(theme: none)
  show raw: set text(font: mono-fonts)
  show raw.where(block: false): it => text(font: mono-fonts, size: 0.88em, fill: pal.primary, weight: "semibold", it)
  show link: set text(fill: pal.primary, weight: "semibold")
  if is-draft [
    #metadata(true) <fmind-draft-mode>
  ]
  body
  if title != "" or context-label != "" or date != "" [
    #metadata((title: title, context_label: context-label, date: date)) <fmind-deck-meta>
  ]
}

#let pill(role: "selection", body) = _with-words(body, context {
  let c = palette-state.get()
  let styles = (
    primary: (bg: c.primary, fg: c.canvas),
    selection: (bg: c.selection, fg: c.primary),
    success: (bg: c.success, fg: c.canvas),
    success-surface: (bg: c.success-surface, fg: c.success),
    warning: (bg: c.warning, fg: c.canvas),
    warning-surface: (bg: c.warning-surface, fg: c.warning),
    error: (bg: c.error, fg: c.canvas),
    error-surface: (bg: c.error-surface, fg: c.error),
    information: (bg: c.information, fg: c.canvas),
    type: (bg: c.type, fg: c.canvas),
    muted: (bg: c.panel, fg: c.muted),
  ).at(role, default: (bg: c.selection, fg: c.primary))
  box(
    fill: styles.bg,
    radius: 999pt,
    inset: (x: 12pt, y: 4pt),
    text(font: sans-font, size: 11pt, weight: "semibold", fill: styles.fg, body),
  )
})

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
    footer: none,
  )
  context {
    let c = palette-state.get()
    let is-draft = if draft == auto { _draft-state.get() } else { draft }
    let right-pill = if status-pill != none { status-pill } else if is-draft { "DRAFT" } else { none }
    grid(
      rows: (auto, 1fr, auto),
      row-gutter: 18pt,
      grid(
        columns: (1fr, auto),
        align: (left + horizon, right + horizon),
        if kicker != none { pill(role: "selection", kicker) } else { none },
        if right-pill != none { pill(role: "warning-surface", right-pill) },
      ),
      align(left + horizon)[
        #box(width: 100%, stroke: (left: 5pt + c.primary), inset: (left: 26pt, y: 8pt))[
          #block(width: 760pt)[
            #set par(leading: 0.45em)
            #text(font: sans-font, size: 42pt, weight: "bold", fill: c.primary, title)
            #v(18pt)
            #par(leading: 0.62em)[#text(
              font: sans-font,
              size: 19pt,
              weight: "regular",
              fill: c.foreground,
              subtitle,
            )]
          ]
        ]
      ],
      text(font: sans-font, size: 13pt, fill: c.muted, meta),
    )
  }
  if draft == true [
    #metadata(true) <fmind-draft-mode>
  ]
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
  context {
    let c = palette-state.get()
    let is-draft = if draft == auto { _draft-state.get() } else { draft }
    let bottom-items = ()
    if source != none {
      bottom-items.push(text(font: sans-font, size: 12pt, style: "italic", fill: c.muted, source))
    }
    if footer-note != none {
      bottom-items.push(text(font: sans-font, size: 12.5pt, fill: c.muted, footer-note))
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
          #text(font: sans-font, size: 29pt, weight: "bold", fill: c.primary, title)
          #if takeaway != none {
            v(10pt)
            text(font: sans-font, size: 15pt, weight: "regular", fill: c.muted, takeaway)
          }
        ],
        if is-draft { pill(role: "warning-surface", "DRAFT") },
      ),
      align(left + horizon, body),
      bottom-note,
    )
  }
  if draft == true [
    #metadata(true) <fmind-draft-mode>
  ]
  context [#metadata((
    page: here().page(),
    title: title,
    words: _word-count([#kicker #title #takeaway #source #footer-note #body]),
    appendix: appendix,
  )) <fmind-slide-words>]
  if note != none { speaker-note(note) }
}

// Bold subsection lead above bullets placed under a diagram or visual.
#let subhead(body) = _with-words(body, context text(
  size: 16pt,
  weight: "bold",
  fill: palette-state.get().primary,
  body,
))

// Dashed placeholder reserved strictly for external captures (screenshots, live demos) during /draft.
#let capture-slot(height, label) = _with-words(label, context {
  let c = palette-state.get()
  box(
    width: 100%,
    height: height,
    fill: c.panel,
    stroke: (paint: c.border, thickness: 1.4pt, dash: (6pt, 4pt)),
    radius: 14pt,
    align(center + horizon, text(size: 14.5pt, weight: "semibold", fill: c.muted, label)),
  )
})

// Soft pastel tonal metric card (colorful surface, zero heavy borders).
#let tonal-card(label, value, detail, role: "selection", height: 176pt) = _with-words([#label #value #detail], context {
  let c = palette-state.get()
  let cfg = (
    selection: (bg: c.selection, fg: c.primary),
    primary: (bg: c.selection, fg: c.primary),
    success: (bg: c.success-surface, fg: c.success),
    warning: (bg: c.warning-surface, fg: c.warning),
    error: (bg: c.error-surface, fg: c.error),
    panel: (bg: c.panel, fg: c.foreground),
    information: (bg: c.panel, fg: c.information),
  ).at(role, default: (bg: c.selection, fg: c.primary))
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
      text(size: 14.5pt, fill: c.foreground, detail),
    )),
  )
})

// Soft tonal rollout step tile (no heavy border strokes).
#let step-tile(num, title, detail, role: "panel", height: 162pt) = _with-words([Step #num #title #detail], context {
  let c = palette-state.get()
  let cfg = (
    panel: (bg: c.panel, badge: c.primary),
    selection: (bg: c.selection, badge: c.primary),
    success: (bg: c.success-surface, badge: c.success),
  ).at(role, default: (bg: c.panel, badge: c.primary))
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
        fill: c.canvas,
      )[Step #num]),
      v(14pt),
      text(size: 19pt, weight: "bold", fill: c.foreground, title),
      v(10pt),
      text(size: 14pt, fill: c.muted, detail),
    )),
  )
})

#let card(
  title: none,
  badge: none,
  badge-role: "selection",
  fill: auto,
  stroke: none,
  inset: 18pt,
  height: auto,
  body,
) = _with-words([#title #badge #body], context {
  let c = palette-state.get()
  box(
    width: 100%,
    height: height,
    fill: if fill == auto { c.panel } else { fill },
    stroke: stroke,
    radius: 16pt,
    inset: inset,
    align(left + top, {
      if title != none {
        grid(
          columns: (1fr, auto),
          align: (left + horizon, right + horizon),
          column-gutter: 8pt,
          text(font: sans-font, size: 20pt, weight: "bold", fill: c.foreground, title),
          if badge != none { pill(role: badge-role, badge) },
        )
        v(9pt)
      }
      set text(size: 15.5pt, fill: c.foreground)
      body
    }),
  )
})

#let callout(role: "selection", title: none, body) = _with-words([#title #body], context {
  let c = palette-state.get()
  let cfg = (
    selection: (bg: c.selection, border: c.primary, title-fg: c.primary),
    success: (bg: c.success-surface, border: c.success, title-fg: c.success),
    warning: (bg: c.warning-surface, border: c.warning, title-fg: c.warning),
    error: (bg: c.error-surface, border: c.error, title-fg: c.error),
    panel: (bg: c.panel, border: c.border, title-fg: c.foreground),
  ).at(role, default: (bg: c.selection, border: c.primary, title-fg: c.primary))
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
      set text(size: 15pt, fill: c.foreground)
      body
    },
  )
})

// Pure-Typst comparative chart helpers.

#let bar-panel(title, subtitle, rows, width: 100%, height: auto) = _with-words(
  [#title #subtitle #rows.join([ ])],
  context {
    let c = palette-state.get()
    box(
      width: width,
      height: height,
      fill: c.panel,
      radius: 16pt,
      inset: (x: 20pt, y: 16pt),
      stack(
        spacing: 8pt,
        stack(
          spacing: 4pt,
          text(size: 16pt, weight: "bold", fill: c.foreground, title),
          text(size: 12.5pt, fill: c.muted, subtitle),
        ),
        v(4pt),
        ..rows,
      ),
    )
  },
)

#let stacked-bar-row(
  label,
  segments,
  val-text,
  label-weight: "semibold",
  val-color: auto,
  left-width: 112pt,
  right-width: 112pt,
) = _with-words([#label #val-text], context {
  let c = palette-state.get()
  grid(
    columns: (left-width, 1fr, right-width),
    column-gutter: 10pt,
    align: (left + horizon, left + horizon, right + horizon),
    text(size: 13.5pt, weight: label-weight, fill: c.foreground, label),
    box(
      width: 100%,
      height: 18pt,
      radius: 8pt,
      fill: c.canvas,
      clip: true,
      stack(
        dir: ltr,
        spacing: 0pt,
        ..segments.map(((pct, col)) => rect(width: pct * 1%, height: 18pt, fill: resolve-color(c, col, c.primary))),
      ),
    ),
    text(size: 13pt, weight: "bold", fill: resolve-color(c, val-color, c.foreground), val-text),
  )
})

#let broken-bar-row(
  label,
  pct,
  fill-col,
  val-text,
  label-weight: "semibold",
  val-color: auto,
  broken: false,
  left-width: 108pt,
  right-width: 136pt,
) = _with-words([#label #val-text], context {
  let c = palette-state.get()
  grid(
    columns: (left-width, 1fr, right-width),
    column-gutter: 8pt,
    align: (left + horizon, left + horizon, right + horizon),
    text(size: 13.5pt, weight: label-weight, fill: c.foreground, label),
    box(
      width: 100%,
      height: 18pt,
      radius: 8pt,
      fill: c.canvas,
      clip: true,
      {
        if pct > 0 {
          box(
            width: pct * 1%,
            height: 18pt,
            fill: resolve-color(c, fill-col, c.primary),
            {
              if broken {
                place(right + horizon, dx: -10pt, rect(width: 4pt, height: 22pt, fill: c.canvas))
                place(right + horizon, dx: -16pt, rect(width: 4pt, height: 22pt, fill: c.canvas))
              }
            },
          )
        }
      },
    ),
    text(size: 13pt, weight: "bold", fill: resolve-color(c, val-color, c.foreground), val-text),
  )
})

// Inline highlight pill for decisive numbers or asks without prose backticks.
#let hl(body, role: "warning-surface") = _with-words(body, context {
  let c = palette-state.get()
  let styles = (
    warning-surface: (bg: c.warning-surface, fg: c.foreground),
    selection: (bg: c.selection, fg: c.primary),
    success-surface: (bg: c.success-surface, fg: c.success),
    error-surface: (bg: c.error-surface, fg: c.error),
  ).at(role, default: (bg: c.warning-surface, fg: c.foreground))
  box(
    fill: styles.bg,
    radius: 6pt,
    inset: (x: 6pt, y: 2pt),
    outset: (y: 1.5pt),
    text(font: sans-font, weight: "semibold", fill: styles.fg, body),
  )
})

// Side-by-side two-card comparison helper with semantic contrast.
#let split-cards(
  left-title,
  left-body,
  right-title,
  right-body,
  left-badge: none,
  right-badge: "Recommended",
  height: 220pt,
) = _with-words([#left-title #left-badge #left-body #right-title #right-badge #right-body], context {
  let c = palette-state.get()
  grid(
    columns: (1fr, 1fr),
    column-gutter: 18pt,
    card(title: left-title, badge: left-badge, badge-role: "muted", fill: c.panel, height: height, left-body),
    card(
      title: right-title,
      badge: right-badge,
      badge-role: "primary",
      fill: c.selection,
      height: height,
      right-body,
    ),
  )
})

// Fixed-width page wrapper for standalone PNG/SVG visual cards.
#let brand-card(width: 640pt, margin: 16pt, fill: auto, palette: none, body) = {
  let pal = resolve-palette(palette)
  palette-state.update(pal)
  set page(width: width, height: auto, margin: margin, fill: if fill == auto { pal.canvas } else { fill })
  set text(font: sans-font, size: 15pt, fill: pal.foreground)
  set par(leading: 0.55em, spacing: 0.7em)
  set raw(theme: none)
  show raw: set text(font: mono-fonts)
  show raw.where(block: false): it => text(font: mono-fonts, size: 0.88em, fill: pal.primary, weight: "semibold", it)
  show link: set text(fill: pal.primary, weight: "semibold")
  body
}
