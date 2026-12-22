# Features, Rendering & Tooling

v13 configuration, plugins, CLI flags, Zensical setup, agent workflow, and CI hooks.

## Themes (`config.theme`)

- **Customizable**: `base` (only theme accepting arbitrary `themeVariables`).
- **Standard**: `default`, `dark`, `auto`, `neutral`, `forest`.
- **Modern / legacy**: `neo`, `neo-dark`, `classic`, `classic-dark`, `redux-dark`, `redux-dark-color`.

## Layouts and optional v13 plugins

Default `npm:mermaid` ships all 34 diagram engines (zero runtime deps, DOM-free SVG and ASCII/Unicode). Optional plugins register via `--plugin <pkg>` or `@mermaid-js/mermaid-max`:

| Feature           | Config key          | Package                           |
| ----------------- | ------------------- | --------------------------------- |
| ELK routing       | `layout: elk`       | `@mermaid-js/layout-elk`          |
| Grid placement    | `layout: grid`      | `@mermaid-js/layout-grid`         |
| Mindmap tidy tree | `layout: tidy-tree` | `@mermaid-js/layout-tidy-tree`    |
| Hand-drawn look   | (removed `look`)    | `@mermaid-js/plugin-hand-drawn`   |
| Raw HTML labels   | `html.labels`       | `@mermaid-js/plugin-html-labels`  |
| Custom icon packs | icon registry       | `@mermaid-js/plugin-icons`        |
| Click callbacks   | interactions        | `@mermaid-js/plugin-interactions` |

## Built-in v13 CLI (`mermaid`)

Zero browser or Puppeteer dependency (Node >= 20). Exit codes: `0` ok, `1` error, `2` unsupported format.

```bash
mermaid render diagram.mmd --format svg --warnings > diagram.svg
mermaid render diagram.mmd --format ascii --charset unicode --width auto
mermaid render diagram.mmd --format svg --plugin @mermaid-js/layout-elk
mermaid font-table path/to/font.woff2 > font-table.json
```

Warnings with `--warnings` (exit `0` unless `check_mermaid.py --strict-warnings`): `CONFIG_UNKNOWN_KEY`, `CONFIG_REMOVED_KEY` (`htmlLabels`), `CONFIG_SECURE_KEY`, `LOOK_REMOVED`, `MARKDOWN_NOT_READ`, `HTML_NOT_RENDERED`, `ELK_NOT_INSTALLED`, `GRID_NOT_INSTALLED`, `TIDY_TREE_NOT_INSTALLED`.

## Zensical integration

```toml
[project.markdown_extensions.pymdownx.superfences]
custom_fences = [
  { name = "mermaid", class = "mermaid", format = "pymdownx.superfences.fence_code_format" },
]
```

- **Privacy plugin**: `zensical-ui` loads `unpkg.com/mermaid@12/dist/mermaid.min.js` (~5.5 MB), so add `"unpkg.com/mermaid@*"` to `privacy.assets_include` to self-host it.
- **v13 preload (experimental)**: `extra_javascript = ["https://unpkg.com/mermaid@13/dist/mermaid.min.js"]` (~2.6 MB) works in light mode, but breaks arrow and sequence-label contrast in `slate` dark mode because Zensical hardcodes `theme: "default"` with v12 CSS. With `privacy` enabled, both v12 and v13 bundles are mirrored.
- **Dark mode and previews**: Omit `theme` and `themeVariables` so GitHub and Zensical handle light and dark modes natively. Keep opaque `#ffffff` fills with `#202124` ink only when explicitly using `theme: base` for standalone light exports, and scope `zensical.extensions.preview` away from Mermaid blocks.
- **Strict targets**: Pre-render v13-only diagrams to SVG and embed `<img>` beside the `.mmd` source.

## AI-agent workflow

- **Validate every edit**: Run [check_mermaid.py](../scripts/check_mermaid.py) with `--strict-warnings` after any diagram change. Markdown fences enforce GitHub/Zensical portability unless `--allow-v13-only` is passed, and `--exclude GLOB` skips reference catalogs.
- **Preview topology**: Use `--format ascii` (zero browser) before exporting SVG.
- **Critique and Docs**: Rasterize SVGs via Typst (`--format png --ppi 192`) for `fmind-review-visuals` or `write/doc`.
- **Generate from code**: Prefer `tach show --mermaid -o -` and `likec4 gen mermaid` over hand-drawn architecture boxes.

## Project CI, Lefthook, and legacy `mmdc`

- **Local task** (docs, Python, and Go starters use global `npm:mermaid`):

```toml
[tasks."check:mermaid"]
description = "Validate Mermaid diagrams in README.md, docs/, and .mmd files (strict v13)"
run = "python3 -I ~/.agents/skills/diagrams-as-code/references/mermaid/scripts/check_mermaid.py --strict-warnings ."
```

- **Portable CI**: Pin `node` and `"npm:mermaid"` in `mise.toml`, then vendor `check_mermaid.py` or run `mermaid render --format svg --warnings`.
- **Lefthook staged hook** (active in `fmind/dot`, commented in docs starter):

```yaml
- name: check mermaid (staged)
  glob: "**/*.{md,mmd}"
  run: python3 -I ~/.agents/skills/diagrams-as-code/references/mermaid/scripts/check_mermaid.py --strict-warnings -- {staged_files}
```

- **Legacy `mmdc` and `fmind.json`**: `@mermaid-js/mermaid-cli` (`12.2.0`) bundles Mermaid 12 plus Puppeteer (`ignore-scripts=true` needs `PUPPETEER_EXECUTABLE_PATH` and reviewed `chromium-bidi` exemptions), so keep it only for `--configFile ~/.agents/themes/mermaid/fmind.json`. In v13, `fmind.json` passes `theme`, `layout`, `fontFamily`, and 183 `themeVariables`, while `look` (`LOOK_REMOVED`) and 11 `xyChart.*` keys (`CONFIG_UNKNOWN_KEY`) warn (owned by `fmind/theme`).
