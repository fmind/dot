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
- **Classic dark-safe (v12 + v13)**: `flowchart`, `sequenceDiagram`, `classDiagram`, `stateDiagram-v2`, and `erDiagram` read `--md-mermaid-*`.
- **Portable `-beta` (v12)**: `architecture-beta`, `block-beta`, `xychart-beta`, `sankey-beta` (verify `kanban`, `packet`, `treemap`, `radar`).
- **v13-only (pre-render SVG/PNG)**: `swimlane`, `zenuml`, `c4-beta`, `treeView`, `usecase`, `agentflow`, `eventmodeling`.
- Also v13-only: `venn`, `wardley`, `cynefin`, `ishikawa`, `railroad`, `json`, `yaml`.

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

### 4. Validate and render with v13 CLI

- Pipe fences or `.mmd` to `mermaid render --warnings` (`npm:mermaid` v13, Node >= 20, exit `0` ok, `1` error, `2` bad format).
- Check both Light and Dark renders for clipping, crossings, wrap drift, contrast, and width.
- Warning codes: `CONFIG_UNKNOWN_KEY`, `CONFIG_REMOVED_KEY` (`htmlLabels`), `CONFIG_SECURE_KEY`, `LOOK_REMOVED`, `MARKDOWN_NOT_READ`.
- Also check `HTML_NOT_RENDERED`, `ELK_NOT_INSTALLED`, `GRID_NOT_INSTALLED`, `TIDY_TREE_NOT_INSTALLED`.
- Plugins (`--plugin` or `@mermaid-js/mermaid-max`): `@mermaid-js/layout-{elk,grid,tidy-tree}` and `plugin-{hand-drawn,html-labels,icons,interactions}`.
- Generate code maps with `tach show --mermaid -o -`. Rasterize SVGs via Typst (`#image("diagram.svg")`, `--format png --ppi 192`).

```bash
mermaid render diagram.mmd --format svg --warnings > diagram.svg
mermaid render diagram.mmd --format ascii --charset unicode --color auto --width auto
mermaid render diagram.mmd --format svg --plugin @mermaid-js/layout-elk
mermaid font-table path/to/font.woff2 > font-table.json
```

### 5. Zensical and themed exports

- **Zensical baseline**: Enabled in [zensical.toml](../../docs/references/site/templates/zensical.toml) via `unpkg.com/mermaid@12/dist/mermaid.min.js` (~5.5 MB).
- Mirror it with `privacy.assets_include` (`"unpkg.com/mermaid@*"`).
- **Dark mode and zoom**: `~/.agents/themes/zensical/fmind.css` themes the 5 classic types.
- No native zoom (`zensical/ui#353`), so keep diagrams compact and scope `zensical.extensions.preview` away from Mermaid blocks.
- **v13 preload trap**: `extra_javascript` (`unpkg.com/mermaid@13/dist/mermaid.min.js`, ~2.6 MB) breaks `slate` dark-mode contrast and mirrors v12 + v13.
- Pre-render v13-only types via `<picture>` or a light card instead.
- **Themed exports**: Merge `~/.agents/themes/mermaid/fmind.json` (`theme: base`, `xyChart` in `themeVariables`, omit `mmdc`, `look`, `layout: dagre`).
- **Dark-mode CSS**: Host pages include `~/.agents/themes/mermaid/fmind.css` because v13 removed `themeCSS`.
- **Font tables**: `fontTables` is JS-API-only (`initialize({ fontTables })`), needing a Node wrapper if standalone Google Sans SVGs clip labels.

## Gotchas

- **Bare `#` in `sequenceDiagram`**: Truncates silently (`Ticket #412` -> `Ticket`). Write `Ticket 412` or `#35;`.
- **Markdown labels**: Wrap in backticks (``A["`**bold**`"]``) or v13 warns `MARKDOWN_NOT_READ`.
- **Raw HTML or `<br/>`**: Prints literally (`HTML_NOT_RENDERED`). Keep labels short and put detail below.
- **Plugin fallback**: `elk`, `grid`, and `tidy-tree` fall back unless `@mermaid-js/layout-*` is registered.
- **Global `layout: dagre`**: Flattens v13 mindmaps into ~8:1 horizontal strips. Omit `layout` from shared configs.
