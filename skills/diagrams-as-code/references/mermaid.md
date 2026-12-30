---
name: mermaid
description: "Author and validate Mermaid diagrams across Markdown, GitHub, Zensical, and CLI renderers."
---

# Mermaid Diagram Standard

Default doc diagram format ([syntax](https://mermaid.js.org/intro/syntax-reference.html)): one text source renders in GitHub, Zensical, and CLI exports.

## Workflow

### 1. Design for clarity and renderer tier

- **Bare labels**: Use 2 to 3 factual words per node, moving flags and schemas below.
- **Honest topology**: Label only non-obvious edges, using `flowchart LR` up to 4 ranks before `flowchart TB`.
- **Classic dark-safe types**: `flowchart`, `sequenceDiagram`, `classDiagram`, `stateDiagram-v2`, and `erDiagram` auto-theme cleanly across GitHub and Zensical.
- **Newer or experimental types**: Verify rendering and dark-mode contrast in the target viewer first, pre-rendering unsupported types to SVG or PNG.

### 2. Patterns by diagram type

- **Mindmap**: 1 to 2 word leaves, 4 to 5 branches, 2 levels (~18 to 24 nodes). Never set `layout: dagre`.
- **Architecture (C1/C2/C3)**: `flowchart LR`, ~7 to 11 nodes, `([...])` actors, `[(...)]` stores, `-.->` externals, zero crossings.
- **Sequence**: Continuous bare flow, distinct failure tiers, adjacent pairs, messages `< 35` chars, `Note right of` over self-arrows.
- **Quadrant**: Best trade-off in Q1, no empty quadrants, honest order, uniform quotes, zero faked coordinates.
- **Doc / ADR intro**: 6 to 8 node `flowchart LR` (or stacked `direction LR`), gates wired to `subgraph` IDs, `{...}` for checks.
- **ER**: Show `PK`/`FK` plus 2 to 3 fields with crow's foot cardinality.
- **XY / Timeline**: `xychart-beta` `bar` + target `line` on one zero-based Y-axis decoded in `title`. Group `timeline` into balanced `section` phases.

### 3. Configure via YAML frontmatter

- Omit `theme`, `themeVariables`, and hex fills in Markdown `.mmd` so GitHub and Zensical auto-theme light and dark.
- Allow stroke-only `style external fill:none,stroke-dasharray:5 3` for out-of-scope boundaries.
- Never use `%%{init: ...}%%`, `look`, or `htmlLabels`. Reserve `theme: base` for standalone SVG exports.

```mermaid
flowchart LR
  accTitle: Evidence to outcome flow
  accDescr: Evidence informs a decision that produces an outcome.
  Evidence --> Decision --> Outcome
```

### 4. Validate and render with the Mermaid CLI

- Pipe fences or `.mmd` to `mermaid render --warnings` (see `mermaid --help` for exit codes and optional `--plugin` layout or rendering packages).
- Check both Light and Dark renders for clipping, crossings, wrap drift, contrast, and width, resolving every `--warnings` stderr diagnostic.
- Rasterize SVGs via Typst (`#image("diagram.svg")`, `--format png --ppi 192`).

```bash
mermaid render diagram.mmd --format svg --warnings > diagram.svg
mermaid render diagram.mmd --format ascii --charset unicode --color auto --width auto
mermaid render diagram.mmd --format svg --plugin @mermaid-js/layout-elk
mermaid font-table path/to/font.woff2 > font-table.json
```

### 5. Zensical and themed exports

- **Zensical baseline**: Mirror bundled Mermaid assets per [zensical.toml](../../docs/templates/site/zensical.toml) and check `slate` contrast on overrides.
- **Dark mode and previews**: `~/.agents/themes/zensical/fmind.css` themes classic types. Keep diagrams compact and scope `zensical.extensions.preview` off Mermaid.
- **Unsupported types**: Pre-render diagram types unsupported by the target viewer via `<picture>` or a light card instead.
- **Themed exports**: Merge `~/.agents/themes/mermaid/fmind.json` (avoid `mmdc`, `look`, and global `layout: dagre`) and include `~/.agents/themes/mermaid/fmind.css`.
- **Font tables**: Check `mermaid --help` before writing a JS wrapper for `fontTables` if standalone custom-font SVGs clip labels.

## Gotchas

- **Bare `#` in `sequenceDiagram`**: Truncates silently (`Ticket #412` -> `Ticket`). Write `Ticket 412` or `#35;`.
- **Markdown labels**: Wrap in backticks (``A["`**bold**`"]``) so Markdown labels render instead of warning.
- **Raw HTML or `<br/>`**: Prints literally. Keep labels short and put detail below.
- **Plugin fallback**: `elk`, `grid`, and `tidy-tree` fall back unless their layout plugin is registered.
- **Global `layout: dagre`**: Flattens mindmaps into ~8:1 horizontal strips. Omit `layout` from shared configs.
