---
name: mermaid
description: "Author and validate Mermaid diagrams across Markdown, GitHub, Zensical, and CLI renderers."
---

# Mermaid Diagram Standard

Default doc diagram format: one text source renders in GitHub Markdown, Zensical, and CLI exports.

Format selection and brand rules live in [diagrams as code](../../SKILL.md).

## Workflow

### 1. Design for 5-second clarity

- **One question per diagram**: Split extra stories out, and move flags, schemas, and options to prose or a table below.
- **Concrete, bare labels**: Use 1 short line of 2 to 3 factual words per node, avoiding empty placeholders (`Stack`, `Tooling`), parenthetical subtitles, slogans, or separators (`·`, `+`).
- **Directed verbs, honest topology**: Label only non-obvious edges with short verbs (`read logs`), skip self-evident echoes, and keep real dependencies and failure tiers distinct.
- **Widescreen first**: Use `flowchart LR` up to 4 horizontal ranks. Switch to `flowchart TB` or two stacked `direction LR` stages at 5+ ranks or past ~3.5x width/height.
- **Renderer tiers**: Stick to the 5 classic dark-safe types (`flowchart`, `sequenceDiagram`, `classDiagram`, `stateDiagram-v2`, `erDiagram`).
- Check Zensical dark mode on portable types, and pre-render v13-only types to SVG/PNG (see [features and rendering](references/features-and-rendering.md#diagram-compatibility-v12-vs-v13)).

### 2. Patterns by diagram type

- **Mindmap**: One 1 to 2 word item per leaf (no comma lists), 4 to 5 balanced branches, 2 levels past root (~18 to 24 nodes). Never set `layout: dagre`.
- **Architecture (C1/C2/C3)**: One zoom level (~7 to 11 nodes), `flowchart LR` (actors left, core center, dashed externals right), `([...])` actors, `[(...)]` stores, `-.->` secondary/secret calls, zero crossings.
- **Sequence**: Keep continuous bare flow (skip `Note over` banners and `autonumber` on short flows or `alt`), distinct failure tiers (`API` vs `Database`), and adjacent frequent pairs.
- Keep messages `< 35` chars, close fault loops, and use `Note right of` over self-arrows.
- **Quadrant**: Cold-readable orthogonal axes placing the best trade-off in Q1, consistent title frame, zero empty quadrants, honest pairwise order, uniform double quotes, zero faked coordinates.
- **Doc / ADR intro**: Start with a 6 to 8 node `flowchart LR` overview (or two stacked `direction LR` stages in `flowchart TB`).
- Wire gates to `subgraph` IDs, reserve `{...}` for binary checks, and prefer `flowchart` over `stateDiagram-v2`.
- **ER diagram**: Start conceptual (`direction LR`, entities and cardinalities). When keys matter, show 3 to 4 columns (`PK`/`FK` plus key business fields, no audit timestamps) with short verbs and crow's-foot notation.
- **XY chart (`xychart-beta`)**: Pair `bar` with a target `line` on one zero-based Y-axis with explicit units and decode both series in `title`.
- Use bare `bar` only without a threshold, and prefer Altair/Matplotlib for multi-unit axes.
- **Timeline (`timeline`)**: Group periods into balanced `section` phases with 2 to 3 single-line milestones (2 to 3 words, no extra colons). Reserve 1-item strips for sparse executive headers.

### 3. Configure via YAML frontmatter

- Omit `theme`, `themeVariables`, and hardcoded `fill`/`color` hex in Markdown `.mmd` so GitHub and Zensical auto-theme light/dark.
- Allow stroke-only `style external fill:none,stroke-dasharray:5 3` for out-of-scope boundaries.
- Never use `%%{init: ...}%%`, `look`, or `htmlLabels`. Use `theme: base` only for standalone `.mmd` SVG exports.

```mermaid
flowchart LR
  accTitle: Evidence to outcome flow
  accDescr: Evidence informs a decision that produces an outcome.
  Evidence --> Decision --> Outcome
```

### 4. Validate Light and Dark before committing

- Pipe fences or `.mmd` files to `mermaid render --warnings` (`npm:mermaid >= 13`) and inspect **both** Light and Dark renders for clipping, crossings, wrap drift, contrast, and column width.

```bash
mermaid render diagram.mmd --format svg --warnings >/dev/null
mermaid render diagram.mmd --format ascii --color auto
mermaid render diagram.mmd --format svg --warnings > diagram.svg
```

### 5. Render in GitHub and Zensical

- **GitHub and Zensical**: Ship inline portable fences. For v13-only types, pair light/dark SVGs via `<picture>` or frame on `#FFFFFF`. Details live in [features and rendering](references/features-and-rendering.md).
- **Preview and rasterize**: Use `zensical serve` or CLI ASCII over Neovim `live-preview.nvim`, and rasterize SVGs with Typst (`--format png --ppi 192`).

## Gotchas

- **Bare `#` in `sequenceDiagram`**: Truncates silently (`Ticket #412` -> `Ticket`). Use `Ticket 412` or `#35;`.
- **Markdown labels**: Wrap in backticks (``A["`**bold**`"]``) or v13 warns `MARKDOWN_NOT_READ`.
- **No raw HTML or `<br/>`**: Prints literally (`HTML_NOT_RENDERED`). Keep labels short and put details in prose or a table below.
- **Layout plugins**: `elk`, `grid`, and `tidy-tree` fall back unless `@mermaid-js/layout-*` is registered.
- **Global `layout: dagre`**: Flattens v13 mindmaps into ~8:1 horizontal strips. Omit `layout` from shared configs.

## Documentation

- [Features and rendering](references/features-and-rendering.md)
- [Mermaid syntax](https://mermaid.js.org/intro/syntax-reference.html)
- [typst](../typst.md)
