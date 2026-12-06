---
name: mermaid
description: "Author portable Mermaid diagrams in Markdown and GitHub: frontmatter config, validation, and rendering."
---

# Mermaid Diagram Standard

Default technical-doc diagram format: one portable source renders in GitHub Markdown and Mermaid-enabled docs. [Diagrams as code](../SKILL.md) owns format selection and brand rules.

## Workflow

1. **Write portable, minimal source**: keep standard diagrams to 3 to 5 plain nodes (`1` to `3` plain words per box, no multi-line bullet boxes or flag dumps inside nodes) and put technical details in a table below. Use an inline `mermaid` fence for a single page, or `.mmd` when reused or exported standalone.
1. **Configure via frontmatter**: never use `%%{init: ...}%%` or renderer-specific fence flags. For Fmind or `www.fmind.dev` inline Markdown, embed `base` (Mermaid's only customizable theme) with pinned `dagre`/`classic` and used `themeVariables`. For CLI exports, pass `--configFile ~/.agents/themes/mermaid/fmind.json`:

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

1. **Validate and render** with project-pinned `mmdc` (`mise use --pin npm:@mermaid-js/mermaid-cli`, not installed globally):

   ```bash
   mmdc -i diagram.mmd -o diagram.svg -b white --configFile ~/.agents/themes/mermaid/fmind.json
   ```

1. **Inspect the render visually**: rasterize or view the rendered diagram to check clipping, edge crossings, contrast on both light and dark host pages (opaque `#ffffff` canvas prevents dark ink from disappearing in dark mode), spelling, label density, and mobile/slide legibility.
1. **Ship source first**: add SVG/PNG exports only when the target lacks Mermaid rendering, and include `accTitle`/`accDescr` or surrounding prose stating the conclusion.

## Gotchas

- **Point `mmdc` at system Chrome**: Puppeteer downloads are disabled (`Could not find chrome-headless-shell`). Interactive Fish sets `PUPPETEER_EXECUTABLE_PATH`. Elsewhere, pass `PUPPETEER_EXECUTABLE_PATH="$(command -v google-chrome || command -v chromium)" mmdc -i diagram.mmd -o diagram.svg` (macOS: `/Applications/Google Chrome.app/Contents/MacOS/Google Chrome`).
- **Exempt reviewed `chromium-bidi` pins**: `chrome-devtools-npm` publishes `chromium-bidi` without trusted-publisher provenance. Review the exact version and scope `"npm:@mermaid-js/mermaid-cli" = { version = "<exact>", trust_policy_excludes = ["chromium-bidi@<version>"] }`.
- **Set a stable font stack**: declare root `config.fontFamily` so late web fonts do not clip labels. Pass `--no-font-embed` when the host page provides fonts (`mmdc` 12 embeds ~170 KB of default fonts).
- **Pin layout and look across Mermaid 11/12**: Mermaid 12 (`mmdc`, Zensical 0.0.73+) defaults to ELK (ignoring `flowchart.diagramPadding`) and `neo`. Set root `config.layout: dagre` and `config.look: classic` to match Mermaid 11 renderers.
- **Disable HTML labels for non-browser SVG consumers**: set root `config.htmlLabels: false` (omit deprecated `flowchart.htmlLabels`) before importing into docs, ImageMagick, or librsvg, which drop `<foreignObject>` text.
- **Keep source portable and grounded**: avoid HTML tags (strict previews strip `<br/>` into `Line1Line2`, so use single-line `"Title (Detail)"` labels instead of multi-bullet boxes), remote images, JS callbacks, renderer plugins, cryptic IDs, and unverified components/metrics. Split crowded diagrams (`LR` for processes, `TD` for hierarchies).
- **Avoid bare `#` in `sequenceDiagram` labels**: Mermaid treats `#` inside sequence message text as a character-entity/comment marker and silently truncates the label (`Ticket #412` renders as `Ticket`). Write `Ticket 412` instead and verify the rendered SVG/PNG.

## Documentation

- [Syntax reference](https://mermaid.js.org/intro/syntax-reference.html) · [Theming](https://mermaid.js.org/config/theming) · [Mermaid CLI](https://github.com/mermaid-js/mermaid-cli)
- Releases: [Mermaid](https://github.com/mermaid-js/mermaid/releases) · [Mermaid CLI](https://github.com/mermaid-js/mermaid-cli/releases)
- Companion guides: [typst](typst.md) (composed user-doc illustrations and KPI cards), [svg](svg/GUIDE.md) (logos and geometric marks), [d2](d2.md) (routed architecture graphs).
