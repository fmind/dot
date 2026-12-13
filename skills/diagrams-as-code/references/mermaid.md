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
- For Fmind or `www.fmind.dev` inline Markdown, embed `base` (Mermaid's only customizable theme) with pinned `dagre`/`classic` and used `themeVariables`, and pass `--configFile ~/.agents/themes/mermaid/fmind.json` on CLI exports.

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

- Render with project-pinned `mmdc` (`mise use --pin npm:@mermaid-js/mermaid-cli`, not global), and inspect visually for clipping, edge crossings, light/dark contrast (opaque `#ffffff` canvas keeps dark ink visible in dark mode), spelling, label density, and mobile legibility.
- Ship source first (adding SVG or PNG exports only when the target lacks Mermaid rendering) with `accTitle`/`accDescr` or surrounding prose stating the conclusion.

```bash
mmdc -i diagram.mmd -o diagram.svg -b white --configFile ~/.agents/themes/mermaid/fmind.json
```

## Gotchas

- **Point `mmdc` at system Chrome**: Puppeteer downloads are disabled (`Could not find chrome-headless-shell`), and interactive Fish sets `PUPPETEER_EXECUTABLE_PATH`. Elsewhere, pass `PUPPETEER_EXECUTABLE_PATH="$(command -v google-chrome || command -v chromium)" mmdc -i diagram.mmd -o diagram.svg` (macOS: `/Applications/Google Chrome.app/Contents/MacOS/Google Chrome`).
- **Exempt reviewed `chromium-bidi` pins**: `chrome-devtools-npm` publishes `chromium-bidi` without trusted-publisher provenance, so review the exact version and scope `"npm:@mermaid-js/mermaid-cli" = { version = "<exact>", trust_policy_excludes = ["chromium-bidi@<version>"] }`.
- **Fonts and Mermaid 11/12 layout parity**: Declare root `config.fontFamily` so late web fonts do not clip labels, pass `--no-font-embed` when the host page provides fonts (`mmdc` 12 embeds ~170 KB), and pin root `config.layout: dagre` plus `config.look: classic` because Mermaid 12 (`mmdc`, Zensical `0.0.73+`) defaults to ELK (ignoring `flowchart.diagramPadding`) and `neo`.
- **Non-browser SVG consumers and portable labels**: Set root `config.htmlLabels: false` (omit deprecated `flowchart.htmlLabels`) before importing into docs, ImageMagick, or librsvg (which drop `<foreignObject>` text). Avoid HTML tags (`<br/>` strips into `Line1Line2` in strict previews, so use single-line `"Title (Detail)"`), remote images, JS callbacks, renderer plugins, cryptic IDs, and unverified metrics, splitting crowded diagrams (`LR` for processes, `TD` for hierarchies).
- **Avoid bare `#` in `sequenceDiagram` labels**: Mermaid treats `#` inside sequence messages as an entity or comment marker and truncates (`Ticket #412` renders as `Ticket`), so write `Ticket 412` and inspect the render.

## Documentation

- [Mermaid syntax reference](https://mermaid.js.org/intro/syntax-reference.html)
- [Mermaid theming](https://mermaid.js.org/config/theming)
- [Mermaid releases](https://github.com/mermaid-js/mermaid/releases)
- [Mermaid CLI](https://github.com/mermaid-js/mermaid-cli) ([releases](https://github.com/mermaid-js/mermaid-cli/releases))
- Companion guides: [typst](typst.md) (composed user-doc illustrations and KPI cards), [svg](svg/GUIDE.md) (logos and geometric marks), [d2](d2.md) (routed architecture graphs).
