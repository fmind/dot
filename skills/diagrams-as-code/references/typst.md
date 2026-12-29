---
name: typst
description: "Compose branded illustrations, concept diagrams, and cards in Typst stdlib with 2x PNG/SVG exports."
---

# Typst Composed Illustrations

Build concept diagrams with [Typst](https://typst.app/docs/reference/layout/) stdlib (`fmind-diagram` in `fmind.typ`) for offline builds, ~5x fewer tokens than `<svg>`, and 2x PNG/SVG exports.

Use [write/slides](../../write/references/slides/GUIDE.md) for 16:9 decks.

## Workflow

### 1. Import `fmind.typ` and compose with native helpers

- Copy `~/.agents/themes/typst/fmind.typ` beside your `.typ` source so builds stay offline without dotfiles (pass `palette: (primary: rgb(...))` to override tokens).
- Use native helpers (`frame`, `diagram-actor`, `diagram-container`, `diagram-component`, `diagram-external`, `diagram-step`, `diagram-terminal`, `flow-arrow`).
- Target ~680 to 720pt width for READMEs and docs, or <= 440pt for Google Docs per [write/doc](../../write/references/doc/GUIDE.md).

```typst
#import "fmind.typ": *
#show: fmind-diagram.with(margin: 20pt, size: 13pt)

#frame(
  inset: 18pt,
  grid(
    columns: (150pt, 54pt, 175pt, 54pt, 175pt),
    align: horizon,
    diagram-actor(width: 150pt, align(center, strong("User query"))),
    flow-arrow(length: 34pt),
    diagram-container(width: 175pt, align(center, strong("Search gateway"))),
    flow-arrow(length: 34pt),
    diagram-external(width: 175pt, align(center, strong("European search"))),
  ),
)
```

### 2. Compile 2x PNG, embed, and inspect

- Keep `.typ` beside exports, compiling 2x PNG by default and adding `--format svg` only when vector zoom is needed.
- Wrap `<img src="docs/assets/concept.png" alt="Takeaway conclusion" width="960">` in `<a href="docs/assets/concept.png">` with a nearby plain summary.
- Inspect the PNG for zero stderr warnings, generous breathing room, crisp connectors, unclipped labels, and >= 4.5:1 contrast.

```bash
# Copy upstream theme once (omit fmind.typ from Vale/typstyle in that repo):
cp ~/.agents/themes/typst/fmind.typ docs/assets/fmind.typ
# Format via Neovim tinymist (embeds typstyle) or project-pinned typstyle.
typst compile --format png --ppi 192 docs/assets/concept.typ docs/assets/concept.png
```

## Gotchas

- **No `@preview/...` packages**: Universe packages (`fletcher`, `cetz`) trigger cold-cache fetches, whereas stdlib layout stays offline and compact.
- **Avoid root `width: 100%` on `width: auto` pages**: `100%` of `auto` collapses to `0pt`, so use explicit `grid(columns: (...))` or `box(width: ...)` widths.
- **Fonts and warnings**: Pass `--font-path` under `--ignore-system-fonts` or overridden `HOME`.
- Treat any stderr warning (`unknown font family`, unescaped `*`) as failure.
- **Smart quotes in mockups**: Set `#set smartquote(enabled: false)` whenever rendering literal JSON or CLI commands so `"` stays straight.
