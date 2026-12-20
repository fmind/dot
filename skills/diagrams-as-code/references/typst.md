---
name: typst
description: "Compose branded illustrations, concept diagrams, and cards in Typst stdlib with 2x PNG/SVG exports."
---

# Typst Composed Illustrations

Build calm, ultra-simple concept diagrams and step flows with the Typst stdlib (`fmind-diagram` in `@local/fmind:0.1.0`): zero `@preview/...` network packages, ~5x fewer tokens than raw `<svg>`, and crisp 2x PNG or SVG exports. [Diagrams as code](../SKILL.md) owns format selection. Use `fmind-diagram` here for default 3 to 5 box plain flows (`~10` to `15` words total, soft pastel `DESIGN.md` fills, no subtitles or flags inside boxes), and [write/typst-deck](../../write/references/typst-deck/GUIDE.md) (`brand-card` or `fmind-deck`) for fixed-width cards and 16:9 decks (`typst` and `typstyle` are global in `fmind/dot`, or pin per project via `mise use --pin typst && mise lock`).

## Workflow

### 1. Pick one simple mental model

- Aim for 3 to 5 soft-colored boxes and `~10` to `15` plain words total for linear flows.
- For a framed mini C1/C2 architecture card, wrap inputs -> grouped core container (3 inner boxes) -> outputs inside an opaque `#FFFFFF` rounded card (`1pt + c.border` stroke) so it stays crisp on light and dark GitHub themes.
- Keep raw flags and config dumps out of boxes (put them in a table below), and split complex topics into two simple diagrams.

### 2. Import `@local/fmind:0.1.0` and compose with `fmind-diagram`

- Rely on `TYPST_PACKAGE_PATH` pointing to `~/.agents/typst/packages` so `#import "@local/fmind:0.1.0": *` resolves offline (named `palette: "neutral"` and `active-palette()` require `@local/fmind:0.1.0`; if vendoring `~/.agents/themes/typst/fmind.typ` beside `.typ` files, pass a color dict and read `palette-state.get()`, or pass client brand tokens without mixing brands).
- Read tokens inside `context` via `active-palette()` (`c.success-surface` for actors/inputs, `c.selection` for primary steps, dashed border for external fallbacks, plus `flow-arrow`), targeting `~680` to `720pt` for READMEs and docs or `<= 440pt` for Google Docs ([write/doc](../../write/references/doc/GUIDE.md)).

```typst
#import "@local/fmind:0.1.0": *
#show: fmind-diagram.with(margin: 20pt, size: 13pt)

#let soft-box(bg, fg, w, title) = box(
  width: w,
  fill: bg,
  radius: 14pt,
  inset: (x: 18pt, y: 15pt),
  align(center + horizon, text(weight: "bold", fill: fg, title)),
)

#context {
  let c = active-palette()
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

- Keep `.typ` beside exports, compiling 2x PNG by default (add `--format svg` only when vector zoom is needed).
- Wrap `<img src="docs/assets/concept.png" alt="Takeaway conclusion" width="960">` in `<a href="docs/assets/concept.png">` with a nearby plain summary, and inspect the PNG for zero stderr warnings, generous breathing room, crisp connectors, unclipped labels, and `>= 4.5:1` contrast.

```bash
typstyle -l 120 --line-ending lf -i docs/assets/concept.typ
typst compile --format png --ppi 192 docs/assets/concept.typ docs/assets/concept.png
```

## Gotchas

- **No `@preview/...` packages**: Universe packages (`fletcher`, `cetz`) trigger cold-cache fetches, whereas stdlib layout stays offline and compact.
- **Avoid root `width: 100%` on `width: auto` pages**: `100%` of `auto` collapses to `0pt`, so use explicit `grid(columns: (...))` widths or `brand-card` ([write/typst-deck](../../write/references/typst-deck/GUIDE.md)) for fixed-width cards.
- **Fonts and warnings**: Pass `--font-path` to `Google Sans` and `Google Sans Code` under `--ignore-system-fonts` or overridden `HOME`, and treat any Typst stderr warning (`unknown font family`, unescaped `*`) as failure (`tile()` uses `Google Sans Code`).
- **Smart quotes in mockups**: Set `#set smartquote(enabled: false)` whenever rendering literal JSON or CLI commands inside Typst terminal mockups so `"` stays straight.

## Documentation

- [Typst styling](https://typst.app/docs/reference/styling/)
- [Typst layout](https://typst.app/docs/reference/layout/)
- [Typst visualize](https://typst.app/docs/reference/visualize/)
- Companion skills: [d2](d2.md), [svg](svg/GUIDE.md), [write/doc](../../write/references/doc/GUIDE.md), [write/typst-deck](../../write/references/typst-deck/GUIDE.md).
