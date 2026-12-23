---
name: mermaid
description: "Author and validate Mermaid diagrams across Markdown, GitHub, Zensical, and CLI renderers."
---

# Mermaid Diagram Standard

Mermaid is the default doc diagram format: one text source renders in GitHub Markdown, Zensical, and CLI exports.

Format selection and brand rules live in [diagrams as code](../../SKILL.md).

## Workflow

### 1. Pick a diagram and check renderer support

- **Size and scope**: Answer one question per diagram in roughly 10 to 12 nodes max, splitting larger flows into two small diagrams and moving flags, schemas, or IDs to a table below.
- **Semantic node IDs**: Use meaningful node IDs like `CLI["CLI Client"]` instead of `A` or `B` so raw Markdown diffs stay legible to agents and terminal readers.
- Use inline `mermaid` fences for single-page docs, or `.mmd` files when reused or exported standalone.
- Match the type to the renderer:
  - **Default (5 classic, full dark-mode support)**: `flowchart`, `sequenceDiagram`, `classDiagram`, `stateDiagram-v2`, `erDiagram` for `README.md`, plain `docs/*.md`, ADRs, and Zensical dark mode.
  - **Opt-in portable (GitHub, Zensical, v13 CLI)**: `C4Context`, `architecture-beta`, `gantt`, `pie`, `gitGraph`, `journey`, `mindmap`, `timeline`, `quadrantChart`, `requirementDiagram`, `xychart-beta`, `sankey-beta`, `block-beta`, `kanban`, `packet-beta`, `radar-beta`, `treemap-beta`, `info` (inspect in Zensical dark mode before shipping).
  - **v13-only** (pre-render SVG/PNG for GitHub and Zensical): `swimlane`, `c4-beta`, `usecase`, `agentflow`, `eventmodeling`, `treeView`, `venn`, `wardley`, `cynefin`, `ishikawa`, `railroad`, `json`, `yaml`, `zenuml`.
- Pick starters from [core diagrams](references/catalog-core.md), [architecture and planning](references/catalog-architecture.md), or [data, specs, and frameworks](references/catalog-data.md).

### 2. Configure via YAML frontmatter

- Omit `theme` and `themeVariables` in Markdown so GitHub and Zensical switch light/dark automatically (frontmatter only for `layout` or `title`).
- Never use `%%{init: ...}%%` directives or renderer-specific fence flags.
- Use native YAML frontmatter (for example `theme: base` with `themeVariables`) only for standalone `.mmd` SVG exports.
- Omit `look` and `htmlLabels` in v13 (`LOOK_REMOVED` and `CONFIG_REMOVED_KEY` warn and are ignored).

```mermaid
flowchart LR
  accTitle: Evidence to outcome flow
  accDescr: Evidence informs a decision that produces an outcome.
  Evidence --> Decision --> Outcome
```

### 3. Validate before committing

- Run the official `mermaid render` CLI (`npm:mermaid` >= 13) on standalone `.mmd` files or stdin extracted from Markdown fences.
- Pass `--warnings` to catch ignored keys, missing layout plugins, and unparsed Markdown labels.
- Keep Markdown fences free of v13-only types (`zenuml` included), un-suffixed beta aliases, `%%{init:...}%%`, hardcoded themes, and bare `#` in `sequenceDiagram` labels.
- Inspect rendered SVG/PNG for clipping, crossings, contrast, light/dark legibility, and mobile width.

```bash
# Validate a standalone .mmd diagram with warnings:
mermaid render diagram.mmd --format svg --warnings >/dev/null

# Terminal ASCII/Unicode preview:
mermaid render diagram.mmd --format ascii --color auto

# Branded v13 SVG export (set theme config in diagram frontmatter):
mermaid render diagram.mmd --format svg --warnings > diagram.svg
```

### 4. Render cleanly in GitHub and Zensical

- **GitHub**: Ship inline portable fences (`info` checks the live version). For v13-only diagrams, pair light/dark SVGs via `<picture>` or frame on `#FFFFFF`.
- **Zensical**: Superfences and `privacy` mirroring are enabled by default in `zensical.toml`. Only 5 classic types (`flowchart`, `sequenceDiagram`, `classDiagram`, `stateDiagram-v2`, `erDiagram`) theme for `slate` dark mode and there is no native zoom. See [features and rendering](references/features-and-rendering.md).
- **Local preview**: Prefer `zensical serve` or CLI `--format ascii --color auto` over Neovim `live-preview.nvim` (Mermaid 11.3.0).
- **Raster fallback**: Convert v13 SVGs with Typst (`--format png --ppi 192`) instead of headless Chrome.

## Gotchas

- **Bare `#` in `sequenceDiagram` labels**: Truncates silently with exit 0 (`Ticket #412` -> `Ticket`). Use `Ticket 412` or `#35;`.
- **Markdown labels need backticks**: Write ``A["`**bold**`"]`` or v13 emits `MARKDOWN_NOT_READ`.
- **No raw HTML or `<br/>`**: v13 prints HTML literally (`HTML_NOT_RENDERED`), so use `"Title (Detail)"`.
- **Layout plugins**: `elk`, `grid`, and `tidy-tree` fall back unless `@mermaid-js/layout-*` is registered.
- **No `mmdc` needed**: `fmind/dot` installs `npm:mermaid` (>= 13, Node >= 20) globally for direct `mermaid render` calls.

## Documentation

- [Core diagrams](references/catalog-core.md)
- [Architecture and planning](references/catalog-architecture.md)
- [Data, specs, and frameworks](references/catalog-data.md)
- [Features and rendering](references/features-and-rendering.md)
- [Mermaid syntax](https://mermaid.js.org/intro/syntax-reference.html)
- [Mermaid releases](https://github.com/mermaid-js/mermaid/releases)
- [typst](../typst.md)
- [likec4](../likec4.md)
