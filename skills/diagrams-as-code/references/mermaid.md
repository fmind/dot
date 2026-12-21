---
name: mermaid
description: "Author portable Mermaid diagrams in Markdown and GitHub: frontmatter config, validation, and rendering."
---

# Mermaid Diagram Standard

Default technical-doc diagram format: one portable source renders in GitHub Markdown and Mermaid-enabled docs. [Diagrams as code](../SKILL.md) owns format selection and brand rules.

## Workflow

### 1. Write portable, minimal source

- Keep standard diagrams to 3 to 5 plain nodes (`1` to `3` plain words per box, no multi-line bullet boxes or flag dumps inside nodes) and put technical details in a table below.
- Use an inline `mermaid` fence for a single page, or `.mmd` when reused or exported standalone.

### 2. Configure via YAML frontmatter

- Never use `%%{init: ...}%%` or renderer-specific fence flags.
- For Fmind or `www.fmind.dev` inline Markdown, embed `base` (Mermaid's only customizable theme) with pinned `dagre`/`classic` and used `themeVariables`; v13 `mermaid render` reads YAML frontmatter directly (only legacy `mmdc` exports pass `--configFile ~/.agents/themes/mermaid/fmind.json`).

```mermaid
---
config:
  fontFamily: '"Google Sans", sans-serif'
  layout: dagre
  look: classic
  theme: base
  themeVariables:
    primaryColor: "#ffffff"
    primaryTextColor: "#202124"
    primaryBorderColor: "#174ea6"
    lineColor: "#174ea6"
---
flowchart LR
  Evidence --> Decision --> Outcome
```

### 3. Validate, render, and inspect

- Render standalone SVG or terminal ASCII/Unicode with project-pinned `npm:mermaid` (`>=13.0.0`, Node `>=20`, `mise use --pin npm:mermaid`): zero browser or Puppeteer dependency.
- Inspect renders visually for clipping, edge crossings, light/dark contrast (opaque `#ffffff` canvas keeps dark ink visible in dark mode), spelling, label density, and mobile legibility.
- Ship source first (adding SVG or PNG exports only when the target lacks Mermaid rendering) with `accTitle`/`accDescr` or surrounding prose stating the conclusion.

```bash
mermaid render diagram.mmd --format svg > diagram.svg
# terminal preview or stdin (options: --charset unicode|ascii, --width <N|auto>, --warnings):
mermaid render diagram.mmd --format ascii
# deterministic Node font metrics for TTF/OTF/WOFF2:
mermaid font-table path/to/font.woff2 > font-table.json
```

## Gotchas

- **Pin frontmatter across v13 CLI, GitHub, and Zensical**: `mermaid render` reads YAML frontmatter `config:` directly (enforcing `CONFIG_SECURE_KEY` and `CONFIG_UNKNOWN_KEY` guardrails) and defaults to the `redux` theme in v13, so pin `config.layout: dagre`, `config.look: classic`, `config.theme: base`, `config.themeVariables`, and `config.fontFamily` to keep output consistent everywhere.
- **Raster PNG/PDF without Chrome**: Rasterize v13 SVGs via Typst (`typst compile --format png --ppi 192`). Keep legacy `mmdc` (`npm:@mermaid-js/mermaid-cli`) strictly as a fallback for external `--configFile` exports (`dot_npmrc` sets `ignore-scripts=true`, so pass `PUPPETEER_EXECUTABLE_PATH`, and exempt reviewed `chromium-bidi` pins via `trust_policy_excludes`).
- **Non-browser SVG consumers and portable labels**: Set root `config.htmlLabels: false` (omit deprecated `flowchart.htmlLabels`) before importing into docs, ImageMagick, or librsvg (which drop `<foreignObject>` text). Avoid HTML tags (`<br/>` strips into `Line1Line2` in strict previews, so use single-line `"Title (Detail)"`), remote images, JS callbacks, renderer plugins, cryptic IDs, and unverified metrics, splitting crowded diagrams (`LR` for processes, `TD` for hierarchies).
- **Avoid bare `#` in `sequenceDiagram` labels**: Mermaid treats `#` inside sequence messages as an entity or comment marker and truncates (`Ticket #412` renders as `Ticket`), so write `Ticket 412` and inspect the render.

## Documentation

- [Mermaid syntax reference](https://mermaid.js.org/intro/syntax-reference.html)
- [Mermaid theming](https://mermaid.js.org/config/theming)
- [Mermaid releases](https://github.com/mermaid-js/mermaid/releases)
- [Mermaid CLI](https://github.com/mermaid-js/mermaid-cli) ([releases](https://github.com/mermaid-js/mermaid-cli/releases))
- Companion guides: [typst](typst.md) (composed user-doc illustrations and KPI cards), [svg](svg/GUIDE.md) (logos and geometric marks), [d2](d2.md) (routed architecture graphs).
