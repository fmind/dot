// Shared draft-mode, word-counting, and palette helpers for @local/fmind:0.1.0 (internal).
#import "fmind.typ": colors

#let palette-state = state("fmind-palette", colors)

#let active-palette() = palette-state.get()

#let neutral-palette = (
  primary: rgb("#1f2937"),
  focus: rgb("#4b5563"),
  selection: rgb("#e8eaed"),
)

#let resolve-draft(draft) = {
  if draft != auto {
    assert(type(draft) == bool, message: "draft must be auto or a boolean")
    return draft
  }
  let raw = sys.inputs.at("draft", default: none)
  if raw == none { return false }
  lower(str(raw)) in ("1", "true", "yes")
}

#let resolve-palette(palette) = {
  if palette == none { return colors }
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

#let resolve-color(c, col, fallback) = {
  if col == auto { return fallback }
  if type(col) == str { return c.at(col, default: fallback) }
  col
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

#let draft-pill(size: 9pt, inset: (x: 8pt, y: 2.5pt), weight: "bold") = context {
  let c = palette-state.get()
  box(
    fill: c.warning-surface,
    radius: 999pt,
    inset: inset,
    text(size: size, weight: weight, fill: c.warning)[DRAFT],
  )
}
