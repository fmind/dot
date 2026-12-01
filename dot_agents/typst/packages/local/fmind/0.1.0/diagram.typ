// Palette-aware overlays for upstream fmind.typ diagram and badge helpers.
// Keeps upstream-pinned fmind.typ intact while ensuring palette: "neutral" or client dicts never leak #174ea6.

#import "fmind.typ": colors, mono-fonts, sans-font
#import "_common.typ": palette-state, resolve-color, resolve-palette, with-words

#let fmind-diagram(margin: 4pt, fill: auto, size: 11pt, palette: none, body) = {
  let pal = resolve-palette(palette)
  palette-state.update(pal)
  set page(width: auto, height: auto, margin: margin, fill: if fill == auto { pal.canvas } else { fill })
  set text(font: sans-font, size: size, fill: pal.foreground)
  set raw(theme: none)
  show link: set text(fill: pal.primary)
  show raw.where(block: false): set text(font: mono-fonts, size: 0.92em, fill: pal.primary)
  body
}

#let muted(body) = with-words(body, context text(size: 0.89em, fill: palette-state.get().muted, body))

#let mono(body, fill: auto, weight: "bold") = with-words(body, context {
  let c = palette-state.get()
  text(font: mono-fonts, weight: weight, fill: resolve-color(c, fill, c.primary), body)
})

#let section-label(body) = with-words(body, context align(
  center,
  text(size: 0.86em, weight: "semibold", fill: palette-state.get().muted, body),
))

#let frame(
  fill: auto,
  stroke: auto,
  radius: 12pt,
  inset: (x: 24pt, y: 20pt),
  body,
) = with-words(body, context {
  let c = palette-state.get()
  box(
    fill: resolve-color(c, fill, c.canvas),
    stroke: if stroke == auto { 1pt + c.border } else { stroke },
    radius: radius,
    inset: inset,
    body,
  )
})

#let status-badge(role: "primary", body) = with-words(body, context {
  let c = palette-state.get()
  let palette = (
    primary: c.primary,
    error: c.error,
    warning: c.warning,
    success: c.success,
    information: c.information,
    type: c.type,
  )
  assert(type(role) == str and role in palette, message: "Unknown status-badge role: " + repr(role))
  box(
    fill: palette.at(role),
    radius: 999pt,
    inset: (x: 8pt, y: 3pt),
    text(size: 0.82em, weight: "semibold", fill: c.canvas, body),
  )
})

#let step-badge(n, fill: auto) = with-words(str(n), context {
  let c = palette-state.get()
  circle(
    radius: 8.5pt,
    fill: resolve-color(c, fill, c.primary),
    align(center + horizon, text(fill: c.canvas, weight: "bold", size: 9.5pt, str(n))),
  )
})

#let diagram-container(
  width: auto,
  fill: auto,
  inset: 12pt,
  radius: 9pt,
  body,
) = with-words(body, context {
  let c = palette-state.get()
  box(
    width: width,
    fill: resolve-color(c, fill, c.selection),
    stroke: 1.6pt + c.primary,
    radius: radius,
    inset: inset,
    text(fill: c.foreground, body),
  )
})

#let tile(
  title,
  subtitle,
  width: 220pt,
  fill: auto,
  stroke: none,
  title-fill: auto,
) = with-words([#title #subtitle], context {
  let c = palette-state.get()
  box(
    width: width,
    fill: resolve-color(c, fill, c.selection),
    stroke: stroke,
    radius: 8pt,
    inset: (x: 10pt, y: 7pt),
    align(center, stack(spacing: 4pt, mono(title, fill: resolve-color(c, title-fill, c.primary)), muted(subtitle))),
  )
})

#let flow-arrow(step: none, caption: none, length: 34pt, dir: ltr) = {
  assert(dir in (ltr, rtl, ttb, btt), message: "Unknown flow-arrow dir: " + repr(dir))
  with-words([#step #caption], context {
    let c = palette-state.get()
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
  })
}

#let loop-back(caption, step: none, inset-x: 88pt, fill: auto, body) = with-words(
  [#step #caption #body],
  layout(size => context {
    let c = palette-state.get()
    let bg = resolve-color(c, fill, c.canvas)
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
  }),
)
