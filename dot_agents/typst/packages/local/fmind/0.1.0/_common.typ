// Shared draft-mode, word-counting, and palette helpers for @local/fmind:0.1.0 (internal).
#import "fmind.typ": palette-state, resolve-palette, sans-font

#let active-palette() = resolve-palette(palette-state.get())

#let resolve-draft(draft) = {
  if draft != auto {
    assert(type(draft) == bool, message: "draft must be auto or a boolean")
    return draft
  }
  let raw = sys.inputs.at("draft", default: none)
  if raw == none { return false }
  lower(str(raw)) in ("1", "true", "yes")
}

// Single semantic role-to-surface lookup shared across pills, callouts, cards, tiles, and highlights.
#let role-style(c, role) = {
  let table = (
    primary: (bg: c.primary, fg: c.canvas, border: c.primary, soft-bg: c.selection, soft-fg: c.primary),
    selection: (bg: c.selection, fg: c.primary, border: c.primary, soft-bg: c.selection, soft-fg: c.primary),
    success: (bg: c.success, fg: c.canvas, border: c.success, soft-bg: c.success-surface, soft-fg: c.success),
    success-surface: (
      bg: c.success-surface,
      fg: c.success,
      border: c.success,
      soft-bg: c.success-surface,
      soft-fg: c.success,
    ),
    warning: (bg: c.warning, fg: c.canvas, border: c.warning, soft-bg: c.warning-surface, soft-fg: c.warning),
    warning-surface: (
      bg: c.warning-surface,
      fg: c.warning,
      border: c.warning,
      soft-bg: c.warning-surface,
      soft-fg: c.warning,
    ),
    error: (bg: c.error, fg: c.canvas, border: c.error, soft-bg: c.error-surface, soft-fg: c.error),
    error-surface: (
      bg: c.error-surface,
      fg: c.error,
      border: c.error,
      soft-bg: c.error-surface,
      soft-fg: c.error,
    ),
    information: (bg: c.information, fg: c.canvas, border: c.information, soft-bg: c.panel, soft-fg: c.information),
    type: (bg: c.type, fg: c.canvas, border: c.type, soft-bg: c.panel, soft-fg: c.type),
    panel: (bg: c.panel, fg: c.muted, border: c.border, soft-bg: c.panel, soft-fg: c.foreground),
    muted: (bg: c.panel, fg: c.muted, border: c.border, soft-bg: c.panel, soft-fg: c.muted),
  )
  assert(role in table, message: "unknown role: " + repr(role))
  table.at(role)
}

#let plain-text(it) = {
  if it == none { return "" }
  if type(it) == str { return it }
  if type(it) != content { return str(it) }
  let f = it.func()
  if f == metadata {
    return if type(it.value) == dictionary and "__fmind_words__" in it.value { it.value.__fmind_words__ } else { "" }
  }
  if f == smartquote { return "'" }
  if it == [ ] or f == parbreak or f == linebreak or f == h or f == v { return " " }
  if f == terms.item { return " " + plain-text(it.term) + " " + plain-text(it.description) + " " }
  if f == figure {
    return " " + plain-text(it.body) + " " + plain-text(it.at("caption", default: none)) + " "
  }
  if f == quote {
    return " " + plain-text(it.body) + " " + plain-text(it.at("attribution", default: none)) + " "
  }
  if f in (list.item, enum.item) { return " " + plain-text(it.body) + " " }
  if it.has("text") { return str(it.text) }
  if it.has("child") { return plain-text(it.child) }
  if it.has("body") { return plain-text(it.body) }
  if it.has("children") {
    if it.children.len() == 0 { return "" }
    let sep = if f in (grid, stack, table, list, enum, terms, table.header, table.footer, grid.header, grid.footer) {
      " "
    } else {
      ""
    }
    return it.children.map(plain-text).join(sep)
  }
  ""
}

// Carry visible text across `context` boundaries so `word-count` stays exact for palette-aware components.
#let with-words(src, rendered) = [#metadata((__fmind_words__: plain-text(src)))#rendered]

#let word-count(it) = (
  plain-text(it).trim().split(regex("\\s+")).filter(w => w.contains(regex("[\\p{L}\\p{N}]"))).len()
)

#let pill-box(
  body,
  role: "selection",
  soft: false,
  bg: auto,
  fg: auto,
  size: 11pt,
  weight: "semibold",
  inset: (x: 12pt, y: 4pt),
) = context {
  let st = role-style(active-palette(), role)
  box(
    fill: if bg == auto { if soft { st.soft-bg } else { st.bg } } else { bg },
    radius: 999pt,
    inset: inset,
    text(
      font: sans-font,
      size: size,
      weight: weight,
      fill: if fg == auto { if soft { st.soft-fg } else { st.fg } } else { fg },
      body,
    ),
  )
}

#let draft-pill(size: 9pt, inset: (x: 8pt, y: 2.5pt), weight: "bold") = pill-box(
  [DRAFT],
  role: "warning-surface",
  size: size,
  weight: weight,
  inset: inset,
)
