---
name: typst
description: "Compose branded illustrations, concept diagrams, and cards in Typst stdlib with 2x PNG/SVG exports."
---

# Typst Composed Illustrations

Build calm concept diagrams and step flows with the Typst stdlib (`fmind-diagram` in `fmind.typ`) for offline builds, ~5x fewer tokens than raw `<svg>`, and crisp 2x PNG or SVG exports.

Use [diagrams as code](../SKILL.md) for format selection and [write/slides](../../write/references/slides/GUIDE.md) for 16:9 decks.

## Workflow

### 1. Pick one simple mental model

- Keep linear flows concise with soft-colored boxes and short plain labels.
- For a framed mini C1/C2 card, wrap inputs -> grouped core container -> outputs inside an opaque `#FFFFFF` rounded card (`1pt + c.border` stroke) so light and dark GitHub themes stay crisp.
- Keep raw flags and config dumps out of boxes (put them in a table below), and split complex topics into two simple diagrams.

### 2. Import `fmind.typ` and compose with `fmind-diagram`

- Copy `~/.agents/themes/typst/fmind.typ` beside your `.typ` source so builds stay offline and reproducible without dotfiles (pass `palette: "neutral"` for customer work).
- Read tokens inside `context` via `palette-state.get()` (`c.success-surface` for actors/inputs, `c.selection` for primary steps, dashed border for external fallbacks, plus `flow-arrow`).
- Target ~680 to 720pt width for READMEs and docs, or <= 440pt for Google Docs per [write/doc](../../write/references/doc/GUIDE.md).

```typst
#import "fmind.typ": *
#show: fmind-diagram.with(margin: 20pt, size: 13pt)

#let soft-box(bg, fg, w, title) = box(
  width: w,
  fill: bg,
  radius: 14pt,
  inset: (x: 18pt, y: 15pt),
  align(center + horizon, text(weight: "bold", fill: fg, title)),
)

#context {
  let c = palette-state.get()
  grid(
    columns: (150pt, 54pt, 175pt, 54pt, 175pt),
    align: horizon,
    soft-box(c.success-surface, c.success, 150pt, "User query"),
    flow-arrow(length: 34pt),
    soft-box(c.selection, c.primary, 175pt, "Search gateway"),
    flow-arrow(length: 34pt),
    soft-box(c.selection, c.primary, 175pt, "European search"),
  )
}
```

### 3. Format, compile 2x PNG, embed, and inspect

- Keep `.typ` beside exports, compiling 2x PNG by default and adding `--format svg` only when vector zoom is needed.
- Wrap `<img src="docs/assets/concept.png" alt="Takeaway conclusion" width="960">` in `<a href="docs/assets/concept.png">` with a nearby plain summary.
- Inspect the PNG for zero stderr warnings, generous breathing room, crisp connectors, unclipped labels, and >= 4.5:1 contrast.

```bash
# Copy the upstream theme beside your source once (omit fmind.typ from Vale/typstyle in that repo):
cp ~/.agents/themes/typst/fmind.typ docs/assets/fmind.typ
# Typst and typstyle are global in fmind/dot; pin per project when needed:
# mise use --pin typst && mise lock
typstyle -l 120 --line-ending lf -i docs/assets/concept.typ
typst compile --format png --ppi 192 docs/assets/concept.typ docs/assets/concept.png
```

## Gotchas

- **No `@preview/...` packages**: Universe packages (`fletcher`, `cetz`) trigger cold-cache fetches, whereas stdlib layout stays offline and compact.
- **Avoid root `width: 100%` on `width: auto` pages**: `100%` of `auto` collapses to `0pt`, so use explicit `grid(columns: (...))` or `box(width: ...)` widths.
- **Fonts and warnings**: Pass `--font-path` to Google Sans and Google Sans Code under `--ignore-system-fonts` or overridden `HOME`, treating any stderr warning (`unknown font family`, unescaped `*`) as failure.
- **Smart quotes in mockups**: Set `#set smartquote(enabled: false)` whenever rendering literal JSON or CLI commands so `"` stays straight.

## Documentation

- [Typst styling](https://typst.app/docs/reference/styling/)
- [Typst layout](https://typst.app/docs/reference/layout/)
- [Typst visualize](https://typst.app/docs/reference/visualize/)
- [mermaid](mermaid/GUIDE.md)
- [svg](svg/GUIDE.md)
- [write/doc](../../write/references/doc/GUIDE.md)
- [write/slides](../../write/references/slides/GUIDE.md)
