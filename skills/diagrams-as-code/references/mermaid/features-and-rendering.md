# Features, Rendering & Tooling

v13 configuration, plugins, CLI flags, Zensical setup, and CI hooks.

## Themes (`config.theme`)

- **Customizable**: `base` (accepts `themeVariables`).
- **Standard**: `default`, `dark`, `auto`, `neutral`, `forest`.
- **Modern / legacy**: `neo`, `neo-dark`, `classic`, `classic-dark`, `redux-dark`, `redux-dark-color`.

## Diagram compatibility (v12 vs v13)

- **Classic dark-mode-safe types** (GitHub and Zensical v12 + v13 CLI): `flowchart`, `sequenceDiagram`, `classDiagram`, `stateDiagram-v2`, `erDiagram`.
- **Portable with `-beta` suffix** on GitHub/Zensical v12: `architecture-beta`, `block-beta`, `xychart-beta`, `sankey-beta` (also check target v11+ support for `kanban`, `packet`, `treemap`, `radar`).
- **v13-only types** (pre-render to SVG/PNG beside `.mmd` sources): `swimlane`, `zenuml`, `c4-beta`, `treeView`, `usecase`, `agentflow`, `eventmodeling`.
- Also `venn`, `wardley`, `cynefin`, `ishikawa`, `railroad`, `json`, `yaml`.

## Layouts and v13 plugins

`npm:mermaid` ships all 34 engines (DOM-free SVG and ASCII/Unicode). Register plugins via `--plugin <pkg>` or `@mermaid-js/mermaid-max`:

| Feature        | Key                 | Package                           |
| -------------- | ------------------- | --------------------------------- |
| ELK routing    | `layout: elk`       | `@mermaid-js/layout-elk`          |
| Grid layout    | `layout: grid`      | `@mermaid-js/layout-grid`         |
| Tidy tree      | `layout: tidy-tree` | `@mermaid-js/layout-tidy-tree`    |
| Hand-drawn     | (removed `look`)    | `@mermaid-js/plugin-hand-drawn`   |
| HTML labels    | `html.labels`       | `@mermaid-js/plugin-html-labels`  |
| Icon packs     | icon registry       | `@mermaid-js/plugin-icons`        |
| Click handlers | interactions        | `@mermaid-js/plugin-interactions` |

## v13 CLI

Zero browser dependency (Node >= 20). Exit codes: `0` ok, `1` error, `2` unsupported format.

```bash
mermaid render diagram.mmd --format svg --warnings > diagram.svg
mermaid render diagram.mmd --format ascii --charset unicode --color auto --width auto
mermaid render diagram.mmd --format svg --plugin @mermaid-js/layout-elk
mermaid font-table path/to/font.woff2 > font-table.json
```

`--warnings` codes to inspect: `CONFIG_UNKNOWN_KEY`, `CONFIG_REMOVED_KEY` (`htmlLabels`), `CONFIG_SECURE_KEY`, `LOOK_REMOVED`, `MARKDOWN_NOT_READ`.

Also inspect `HTML_NOT_RENDERED`, `ELK_NOT_INSTALLED`, `GRID_NOT_INSTALLED`, `TIDY_TREE_NOT_INSTALLED`.

## Zensical integration

Enabled by default in `docs/references/site/templates/zensical.toml`:

```toml
[project.markdown_extensions.pymdownx.superfences]
custom_fences = [
  { name = "mermaid", class = "mermaid", format = "pymdownx.superfences.fence_code_format" },
]
```

- **Privacy**: `zensical-ui` loads `unpkg.com/mermaid@12/dist/mermaid.min.js` (~5.5 MB), and `privacy.assets_include` mirrors `"unpkg.com/mermaid@*"`.
- **Dark mode**: Only 5 classic types (`flowchart`, `sequenceDiagram`, `classDiagram`, `stateDiagram-v2`, `erDiagram`) read `--md-mermaid-*`.
- `~/.agents/themes/zensical/fmind.css` themes light mode and dark-mode overrides automatically.
- Inspect newer types in `slate` dark mode.
- **Zoom and preview**: No native zoom (`zensical/ui#353` closed), so keep diagrams compact. Prefer `zensical serve` or CLI `--format ascii --color auto`.
- **v13 preload (experimental)**: `extra_javascript = ["https://unpkg.com/mermaid@13/dist/mermaid.min.js"]` (~2.6 MB) breaks arrow/label contrast in `slate` dark mode and mirrors both v12 and v13 under `privacy`.
- **Safety**: Omit `theme` in Markdown. Scope `zensical.extensions.preview` away from Mermaid blocks, and pre-render v13-only types (including `zenuml`) beside `.mmd` sources (`<img>` or `<picture>`).

## AI-agent workflow

- **Validate**: Pipe edited diagrams (or standalone `.mmd` files) to `mermaid render --format svg --warnings >/dev/null` and inspect stderr warnings.
- **Preview and critique**: Use `--format ascii --color auto` and rasterize SVGs via a Typst wrapper (`typst compile --format png --ppi 192`).
- **Generate from code**: Prefer `tach show --mermaid -o -`.

## Themed exports and font tables

- **Themed exports**: Pipe `mermaid render - --format svg --warnings` with `~/.agents/themes/mermaid/fmind.json` merged into YAML frontmatter.
- Set `theme: base` with `xyChart` nested inside `themeVariables`, and omit `mmdc`, `look`, and `layout: dagre`.
- **Dark-mode CSS**: Because Mermaid v13 removed `themeCSS`, host pages can include `~/.agents/themes/mermaid/fmind.css` (distinct from `zensical/fmind.css`).
- That stylesheet gives borderless edge labels, sequence text halos, and calm dark-mode subgraphs.
- **Font tables**: `mermaid font-table` builds JSON width tables, but `fontTables` is JS-API-only (`initialize({ fontTables })`), requiring a Node wrapper if standalone Google Sans SVGs clip labels.
