---
name: mermaid
description: "Author and validate Mermaid diagrams across Markdown, GitHub, Zensical, and CLI renderers."
---

# Mermaid Diagram Standard

Default doc diagram format: one text source renders in GitHub Markdown, Zensical, and CLI exports.

Format selection and brand rules live in [diagrams as code](../../SKILL.md).

## Workflow

### 1. Pick a diagram and check renderer support

- **Size and IDs**: Answer one question in ~10 to 12 nodes with semantic IDs (`CLI["CLI Client"]`). Move flags, schemas, and IDs to a table below.
- **Renderer tiers**: Default to the 5 classic dark-mode-safe types (`flowchart`, `sequenceDiagram`, `classDiagram`, `stateDiagram-v2`, `erDiagram`). Check Zensical dark mode on opt-in portable types, and pre-render v13-only types to SVG/PNG (see [features and rendering](references/features-and-rendering.md#diagram-compatibility-v12-vs-v13)).

### 2. Configure via YAML frontmatter

- Omit `theme` and `themeVariables` in Markdown so GitHub and Zensical auto-theme light/dark (frontmatter only for `layout` or `title`).
- Never use `%%{init: ...}%%`, `look`, or `htmlLabels`. Use `theme: base` only for standalone `.mmd` SVG exports.

```mermaid
flowchart LR
  accTitle: Evidence to outcome flow
  accDescr: Evidence informs a decision that produces an outcome.
  Evidence --> Decision --> Outcome
```

### 3. Validate before committing

- Pipe fences or `.mmd` files to `mermaid render --warnings` (`npm:mermaid >= 13`) and inspect rendered output for clipping, crossings, contrast, and mobile width.

```bash
mermaid render diagram.mmd --format svg --warnings >/dev/null
mermaid render diagram.mmd --format ascii --color auto
mermaid render diagram.mmd --format svg --warnings > diagram.svg
```

### 4. Render in GitHub and Zensical

- **GitHub and Zensical**: Ship inline portable fences. For v13-only types, pair light/dark SVGs via `<picture>` or frame on `#FFFFFF`. Details live in [features and rendering](references/features-and-rendering.md).
- **Preview and rasterize**: Use `zensical serve` or CLI ASCII over Neovim `live-preview.nvim`, and rasterize SVGs with Typst (`--format png --ppi 192`).

## Gotchas

- **Bare `#` in `sequenceDiagram`**: Truncates silently (`Ticket #412` -> `Ticket`). Use `Ticket 412` or `#35;`.
- **Markdown labels**: Wrap in backticks (``A["`**bold**`"]``) or v13 warns `MARKDOWN_NOT_READ`.
- **No raw HTML or `<br/>`**: Prints literally (`HTML_NOT_RENDERED`). Use `"Title (Detail)"`.
- **Layout plugins**: `elk`, `grid`, and `tidy-tree` fall back unless `@mermaid-js/layout-*` is registered.

## Documentation

- [Features and rendering](references/features-and-rendering.md)
- [Mermaid syntax](https://mermaid.js.org/intro/syntax-reference.html)
- [typst](../typst.md)
