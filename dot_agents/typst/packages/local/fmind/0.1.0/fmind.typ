// Fmind light theme and diagram components for Typst (standard library only).
// Docs: https://typst.app/docs/reference/styling/ · https://typst.app/docs/reference/scripting/#modules
//
// Copy fmind.typ beside your .typ sources and import it:
//
//   #import "fmind.typ": *
//   #show: fmind-diagram
//
// Colors, typography, chart series and diagram-* components match DESIGN.md.
// Pass `palette: "neutral"` or `palette: (primary: rgb(...), ...)` to `fmind-doc` or `fmind-diagram`
// to override document and component colors, or call `palette-state.update(...)`
// to override diagram components dynamically.

#let colors = (
  canvas: rgb("#ffffff"),
  panel: rgb("#f1f3f4"),
  border: rgb("#9aa0a6"),
  muted: rgb("#595d62"),
  foreground: rgb("#202124"),
  primary: rgb("#174ea6"),
  focus: rgb("#4285f4"),
  selection: rgb("#d2e3fc"),
  error: rgb("#a50e0e"),
  error-accent: rgb("#ea4335"),
  error-surface: rgb("#fad2cf"),
  warning: rgb("#934900"),
  warning-accent: rgb("#e37400"),
  highlight: rgb("#fbbc04"),
  warning-surface: rgb("#feefc3"),
  success: rgb("#0d652d"),
  success-accent: rgb("#34a853"),
  success-surface: rgb("#ceead6"),
  type: rgb("#681da8"),
  information: rgb("#00636d"),
)

#let neutral-palette = (
  primary: colors.foreground,
  focus: colors.muted,
  selection: colors.panel,
)

#let palette-state = state("fmind-palette", colors)

#let resolve-palette(palette) = {
  if palette == none or palette == colors { return colors }
  if palette == "neutral" { return colors + neutral-palette }
  assert(
    type(palette) == dictionary,
    message: "palette must be none, \"neutral\", or a dictionary of color tokens",
  )
  for key in palette.keys() {
    assert(key in colors, message: "unknown palette token: " + repr(key))
  }
  colors + palette
}

#let _resolve-palette = resolve-palette

#let _current-palette() = resolve-palette(palette-state.get())

#let resolve-color(c, col, fallback) = {
  if col == auto { return fallback }
  if type(col) == str {
    assert(col in c, message: "unknown palette token: " + repr(col))
    return c.at(col)
  }
  col
}

#let _resolve-color = resolve-color

// Categorical chart order from DESIGN.md: neutral hues precede green and red.
#let chart-series = (
  colors.primary,
  colors.information,
  colors.warning,
  colors.type,
  colors.success,
  colors.error,
)

#let sans-font = "Google Sans"
#let mono-fonts = ("Google Sans Code", "DejaVu Sans Mono")

// Paged document show rule for reports, notes and handouts.
// Pass code-theme: "fmind.tmTheme" (from themes/bat/) for syntax-highlighted code blocks;
// the default `none` keeps fenced blocks monochrome on palette colors instead of Typst's stock theme.
#let fmind-doc(paper: "a4", margin: 24mm, size: 11pt, code-theme: none, palette: none, body) = {
  let c = _resolve-palette(palette)
  set page(paper: paper, margin: margin, fill: c.canvas)
  set text(font: sans-font, size: size, fill: c.foreground)
  set par(leading: 0.65em)
  set raw(theme: code-theme)
  show heading: set text(font: sans-font, weight: "bold", fill: c.foreground)
  show heading.where(level: 1): set text(size: 20pt, fill: c.primary)
  show heading.where(level: 2): set text(size: 15pt, fill: c.primary)
  show heading.where(level: 3): set text(size: 12.5pt, fill: c.primary)
  show link: set text(fill: c.primary)
  show raw.where(block: false): set text(font: mono-fonts, size: 0.92em, fill: c.primary)
  show raw.where(block: true): it => block(
    width: 100%,
    fill: c.panel,
    radius: 9pt,
    inset: 10pt,
    text(font: mono-fonts, size: 9.5pt, fill: c.foreground, it),
  )
  set table(
    stroke: 0.75pt + c.border,
    inset: (x: 8pt, y: 6pt),
    fill: (_, y) => if y == 0 { c.panel } else { c.canvas },
  )
  show table.cell.where(y: 0): set text(weight: "semibold", fill: c.foreground)
  set quote(block: true)
  show quote.where(block: true): it => block(
    width: 100%,
    stroke: (left: 2pt + c.primary),
    inset: (left: 12pt, y: 3pt),
    if it.attribution != none {
      stack(spacing: 4pt, it.body, text(size: 0.9em, fill: c.muted)[— #it.attribution])
    } else {
      it.body
    },
  )
  show figure.caption: set text(size: 9.5pt, fill: c.muted)
  if palette != none { palette-state.update(c) }
  body
}

// Auto-sized canvas show rule for composed diagrams and illustrations.
#let fmind-diagram(margin: 4pt, fill: auto, size: 11pt, palette: none, body) = {
  let c = _resolve-palette(palette)
  set page(width: auto, height: auto, margin: margin, fill: _resolve-color(c, fill, c.canvas))
  set text(font: sans-font, size: size, fill: c.foreground)
  set raw(theme: none)
  show link: set text(fill: c.primary)
  show raw.where(block: false): set text(font: mono-fonts, size: 0.92em, fill: c.primary)
  if palette != none { palette-state.update(c) }
  body
}

#let muted(body) = context text(size: 0.89em, fill: _current-palette().muted, body)

#let mono(body, fill: auto, weight: "bold") = context {
  let c = _current-palette()
  text(font: mono-fonts, weight: weight, fill: _resolve-color(c, fill, c.primary), body)
}

#let section-label(body) = context align(
  center,
  text(size: 0.86em, weight: "semibold", fill: _current-palette().muted, body),
)

#let frame(
  fill: auto,
  stroke: auto,
  radius: 12pt,
  inset: (x: 24pt, y: 20pt),
  body,
) = context {
  let c = _current-palette()
  box(
    fill: _resolve-color(c, fill, c.canvas),
    stroke: if stroke == auto { 1pt + c.border } else { stroke },
    radius: radius,
    inset: inset,
    body,
  )
}

#let status-badge(role: "primary", body) = context {
  let c = _current-palette()
  let roles = (
    primary: c.primary,
    error: c.error,
    warning: c.warning,
    success: c.success,
    information: c.information,
    type: c.type,
  )
  assert(type(role) == str and role in roles, message: "Unknown status-badge role: " + repr(role))
  box(
    fill: roles.at(role),
    radius: 999pt,
    inset: (x: 8pt, y: 3pt),
    text(size: 0.82em, weight: "semibold", fill: c.canvas, body),
  )
}

#let step-badge(n, fill: auto) = context {
  let c = _current-palette()
  circle(
    radius: 8.5pt,
    fill: _resolve-color(c, fill, c.primary),
    align(center + horizon, text(fill: c.canvas, weight: "bold", size: 9.5pt, str(n))),
  )
}

// The seven semantic diagram-* components from DESIGN.md.
#let diagram-group(title, width: auto, inset: 12pt, radius: 9pt, body) = context {
  let c = _current-palette()
  box(
    width: width,
    fill: c.panel,
    stroke: 1pt + c.border,
    radius: radius,
    inset: inset,
    stack(
      spacing: 8pt,
      text(size: 0.86em, weight: "semibold", fill: c.muted, title),
      body,
    ),
  )
}

#let diagram-container(
  width: auto,
  fill: auto,
  inset: 12pt,
  radius: 9pt,
  body,
) = context {
  let c = _current-palette()
  box(
    width: width,
    fill: _resolve-color(c, fill, c.selection),
    stroke: 1.6pt + c.primary,
    radius: radius,
    inset: inset,
    text(fill: c.foreground, body),
  )
}

#let diagram-component(
  width: auto,
  inset: (x: 10pt, y: 7pt),
  radius: 6pt,
  body,
) = context {
  let c = _current-palette()
  box(
    width: width,
    fill: c.canvas,
    stroke: 1pt + c.border,
    radius: radius,
    inset: inset,
    text(fill: c.foreground, body),
  )
}

#let diagram-actor(
  width: auto,
  inset: (x: 12pt, y: 7pt),
  radius: 999pt,
  body,
) = context {
  let c = _current-palette()
  box(
    width: width,
    fill: c.success-surface,
    stroke: 1.6pt + c.success,
    radius: radius,
    inset: inset,
    text(fill: c.foreground, body),
  )
}

#let diagram-external(
  width: auto,
  inset: (x: 10pt, y: 7pt),
  radius: 6pt,
  body,
) = context {
  let c = _current-palette()
  box(
    width: width,
    fill: c.canvas,
    stroke: (paint: c.border, thickness: 1pt, dash: (4pt, 3pt)),
    radius: radius,
    inset: inset,
    text(fill: c.muted, body),
  )
}

#let diagram-step(
  width: auto,
  inset: (x: 10pt, y: 7pt),
  radius: 6pt,
  body,
) = context {
  let c = _current-palette()
  box(
    width: width,
    fill: c.warning-surface,
    stroke: 1pt + c.warning,
    radius: radius,
    inset: inset,
    text(fill: c.foreground, body),
  )
}

#let diagram-terminal(
  width: auto,
  inset: (x: 12pt, y: 7pt),
  radius: 6pt,
  body,
) = context {
  let c = _current-palette()
  box(
    width: width,
    fill: c.foreground,
    stroke: 1pt + c.foreground,
    radius: radius,
    inset: inset,
    text(fill: c.canvas, body),
  )
}

// Composed card, chip, tile and flow helpers for concept illustrations.
#let chip(width: 176pt, radius: 6pt, body) = context {
  let c = _current-palette()
  box(
    width: width,
    fill: c.panel,
    radius: radius,
    inset: (x: 10pt, y: 6.5pt),
    align(center, text(fill: c.foreground, body)),
  )
}

#let tile(
  title,
  subtitle,
  width: 220pt,
  fill: auto,
  stroke: none,
  title-fill: auto,
) = context {
  let c = _current-palette()
  box(
    width: width,
    fill: _resolve-color(c, fill, c.selection),
    stroke: stroke,
    radius: 8pt,
    inset: (x: 10pt, y: 7pt),
    align(center, stack(spacing: 4pt, mono(title, fill: title-fill), muted(subtitle))),
  )
}

#let flow-arrow(step: none, caption: none, length: 34pt, dir: ltr) = {
  assert(dir in (ltr, rtl, ttb, btt), message: "Unknown flow-arrow dir: " + repr(dir))
  context {
    let c = _current-palette()
    let shaft = if dir in (ltr, rtl) {
      line(length: length, stroke: 1.6pt + c.primary)
    } else {
      line(angle: 90deg, length: length, stroke: 1.6pt + c.primary)
    }
    let tip = if dir == ltr {
      polygon(fill: c.primary, (0pt, 0pt), (7pt, 3.8pt), (0pt, 7.6pt))
    } else if dir == rtl {
      polygon(fill: c.primary, (7pt, 0pt), (0pt, 3.8pt), (7pt, 7.6pt))
    } else if dir == ttb {
      polygon(fill: c.primary, (0pt, 0pt), (7.6pt, 0pt), (3.8pt, 7pt))
    } else {
      polygon(fill: c.primary, (3.8pt, 0pt), (7.6pt, 7pt), (0pt, 7pt))
    }
    let arrow = if dir == ltr {
      stack(dir: ltr, spacing: 0pt, align(horizon, shaft), align(horizon, tip))
    } else if dir == rtl {
      stack(dir: ltr, spacing: 0pt, align(horizon, tip), align(horizon, shaft))
    } else if dir == ttb {
      stack(dir: ttb, spacing: 0pt, align(center, shaft), align(center, tip))
    } else {
      stack(dir: ttb, spacing: 0pt, align(center, tip), align(center, shaft))
    }
    let items = ()
    if step != none { items.push(step-badge(step)) }
    items.push(arrow)
    if caption != none { items.push(muted(caption)) }
    align(center + horizon, stack(spacing: 5pt, ..items))
  }
}

#let loop-back(caption, step: none, inset-x: 88pt, fill: auto, body) = layout(size => context {
  let c = _current-palette()
  let bg = _resolve-color(c, fill, c.canvas)
  let body-w = measure(width: size.width, body).width
  let raw-inset = if type(inset-x) == ratio {
    body-w * inset-x
  } else if type(inset-x) == relative {
    body-w * inset-x.ratio + inset-x.length.to-absolute()
  } else if type(inset-x) == length {
    inset-x.to-absolute()
  } else {
    panic("inset-x must be a length, ratio, or relative length: " + repr(inset-x))
  }
  let inset = calc.max(0pt, calc.min(raw-inset, calc.max(0pt, (body-w - 16pt) / 2)))
  let w = calc.max(0pt, body-w - 2 * inset)
  let tag = if step != none {
    stack(dir: ltr, spacing: 6pt, step-badge(step), align(horizon, caption))
  } else {
    caption
  }
  stack(
    spacing: 6pt,
    body,
    box(width: body-w, inset: (bottom: 8pt))[
      #pad(
        left: inset,
        right: inset,
        box(
          width: w,
          height: 22pt,
          stroke: (
            left: 1.6pt + c.primary,
            right: 1.6pt + c.primary,
            bottom: 1.6pt + c.primary,
          ),
          radius: (bottom: 7pt),
        )[
          #place(
            top + left,
            dx: -3.8pt,
            dy: -2pt,
            polygon(fill: c.primary, (3.8pt, 0pt), (7.6pt, 7pt), (0pt, 7pt)),
          )
        ],
      )
      #place(
        bottom + center,
        dy: 8.5pt,
        box(fill: bg, inset: (x: 8pt, y: 1pt), tag),
      )
    ],
  )
})
