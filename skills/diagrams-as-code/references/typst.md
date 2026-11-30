---
name: typst
description: "Compose branded illustrations, concept diagrams, and cards in Typst stdlib with 2x PNG/SVG exports."
---

# Typst Composed Illustrations

Build calm, ultra-simple concept diagrams and step flows with the Typst stdlib (`fmind-diagram` in `@local/fmind:0.1.0`): zero `@preview/...` network packages, ~5x fewer tokens than raw `<svg>`, and crisp 2x PNG or SVG exports. [Diagrams as code](../SKILL.md) owns format selection; use `fmind-diagram` here for default 3 to 5 box plain flows (`~10` to `15` words total, soft pastel `DESIGN.md` fills, no subtitles or flags inside boxes), and [write/typst-deck](../../write/references/typst-deck/GUIDE.md) (`brand-card` / `fmind-deck`) for fixed-width cards and 16:9 decks (`typst` and `typstyle` are global in `fmind/dot`; pin via `mise use --pin typst && mise lock`).

## Workflow

1. **Pick one simple mental model**: aim for 3 to 5 soft-colored boxes and `~10` to `15` plain words total for linear flows, or a **framed mini C1/C2 architecture card** (inputs -> grouped core container with 3 crisp inner boxes -> outputs/controls, wrapped in an opaque `#FFFFFF` rounded card with a `1pt + colors.border` stroke so it stays crisp on both light and dark GitHub themes). Keep raw flags and config dumps out of boxes (put them in a table below) and split complex topics into two simple diagrams instead of crowding one canvas.
1. **Import `@local/fmind:0.1.0` directly**: `TYPST_PACKAGE_PATH` points to `~/.agents/typst/packages`, so `#import "@local/fmind:0.1.0": *` resolves offline with zero file copying. When committing `.typ` sources to a public repo without `@local/fmind`, vendor `~/.agents/themes/typst/fmind.typ` beside the `.typ` file instead (pass named `flow-arrow(caption: ...)` arguments only when targeting vendored `fmind.typ`); for customer work, define their brand tokens (never mix brands).
1. **Compose cleanly with `fmind-diagram`**: prefer borderless soft tonal boxes (`colors.success-surface` for actors/inputs, `colors.selection` for primary steps, dashed border for external fallbacks) and `flow-arrow`. Target `~680` to `720pt` for READMEs/docs, or `<= 440pt` for Google Docs ([write/doc](../../write/references/doc/GUIDE.md)):

   ```typst
   #import "@local/fmind:0.1.0": *
   #show: fmind-diagram.with(margin: 20pt, size: 13pt)

   #let soft-box(bg, fg, w, title) = box(
     width: w, fill: bg, radius: 14pt, inset: (x: 18pt, y: 15pt),
     align(center + horizon, text(weight: "bold", fill: fg, title)),
   )

   #grid(
     columns: (150pt, 54pt, 175pt, 54pt, 175pt),
     align: horizon,
     soft-box(colors.success-surface, colors.success, 150pt, "User query"),
     flow-arrow(length: 34pt),
     soft-box(colors.selection, colors.primary, 175pt, "Search gateway"),
     flow-arrow(length: 34pt),
     soft-box(colors.selection, colors.primary, 175pt, "European search"),
   )
   ```

1. **Format and compile 2x PNG (primary)**, keeping `.typ` beside exports (add `--format svg` only when vector zoom is needed):

   ```bash
   typstyle -l 120 --line-ending lf -i docs/assets/concept.typ
   typst compile --format png --ppi 192 docs/assets/concept.typ docs/assets/concept.png
   ```

1. **Embed and inspect**: wrap `<img src="docs/assets/concept.png" alt="Takeaway conclusion" width="960">` in `<a href="docs/assets/concept.png">` with a nearby plain summary (and optional technical table below); inspect the PNG for zero stderr warnings, generous breathing room, crisp connectors, unclipped labels, and `>= 4.5:1` contrast.

## Gotchas

- **No `@preview/...` packages**: Universe packages (`fletcher`, `cetz`) trigger cold-cache fetches; stdlib layout stays offline and compact.
- **Avoid root `width: 100%` on `width: auto` pages**: `100%` of `auto` collapses to `0pt`. Use explicit `grid(columns: (...))` widths or `brand-card` ([write/typst-deck](../../write/references/typst-deck/GUIDE.md)) for fixed-width cards.
- **Fonts, smart quotes, and warnings**: pass `--font-path` to `Google Sans` and `Google Sans Code` under `--ignore-system-fonts` or overridden `HOME`. Set `#set smartquote(enabled: false)` whenever rendering literal JSON or CLI commands inside Typst terminal mockups so `"` does not become curly quotes. Treat any Typst stderr warning (`unknown font family`, unescaped `*`) as failure; `tile()` uses `Google Sans Code`.

## Documentation

- [Typst styling](https://typst.app/docs/reference/styling/), [Layout](https://typst.app/docs/reference/layout/), [Visualize](https://typst.app/docs/reference/visualize/)
- Companions: [d2](d2.md), [svg](svg/GUIDE.md), [write/doc](../../write/references/doc/GUIDE.md), [write/typst-deck](../../write/references/typst-deck/GUIDE.md).
