---
name: mermaid
description: "Author and validate Mermaid diagrams across Markdown, GitHub, Zensical, and CLI renderers."
---

# Mermaid Diagram Standard

Mermaid is the default technical-doc diagram format because one plain-text source renders inline in GitHub Markdown, Zensical, and CLI exports.

Format selection and brand rules live in [diagrams as code](../../SKILL.md).

## Workflow

### 1. Pick a diagram and check renderer support

- Answer one question per diagram with short plain labels, group larger flows into subgraphs instead of flattening everything, and move flags or IDs into a table below.
- Use inline `mermaid` fences for single-page docs, or `.mmd` files when reused or exported standalone.
- Match the diagram type to the target renderer:
  - **Portable** (GitHub, Zensical, v13 CLI): `flowchart`, `sequenceDiagram`, `classDiagram`, `stateDiagram-v2`, `erDiagram`, `gantt`, `pie`, `gitGraph`, `journey`, `mindmap`, `timeline`, `quadrantChart`, `requirementDiagram`, `xychart-beta`, `sankey-beta`, `C4Context`, `block-beta`, `kanban`, `architecture-beta`, `packet-beta`, `radar-beta`, `treemap-beta`, `info`.
  - **v13-only** (pre-render to SVG or PNG for GitHub and Zensical until they upgrade): `swimlane`, `c4-beta`, `usecase`, `agentflow`, `eventmodeling`, `treeView`, `venn`, `wardley`, `cynefin`, `ishikawa`, `railroad`, `json`, `yaml`.
- Pick starters from [core diagrams](references/catalog-core.md), [architecture and planning](references/catalog-architecture.md), or [data, specs, and frameworks](references/catalog-data.md).

### 2. Configure via YAML frontmatter

- Omit `theme` and `themeVariables` in GitHub Markdown, ADRs, and READMEs so GitHub switches light and dark modes automatically (use YAML frontmatter only for `layout` or `title`).
- Never use legacy `%%{init: ...}%%` directives or renderer-specific fence flags.
- Reserve `theme: base` with `themeVariables` (or `~/.agents/themes/mermaid/fmind.json` via legacy `mmdc`) for standalone light-background SVG/PNG exports or light-only Zensical builds.
- Omit `look` and `htmlLabels` in v13 sources (`LOOK_REMOVED` and `CONFIG_REMOVED_KEY` warn and are ignored, since v13 core renders SVG text only).

```mermaid
flowchart LR
  accTitle: Evidence to outcome flow
  accDescr: Evidence informs a decision that produces an outcome.
  Evidence --> Decision --> Outcome
```

### 3. Always validate syntax before committing

- Run [check_mermaid.py](scripts/check_mermaid.py) on every edited `.md`, `.mdx`, `.mmd`, or directory.
- Pass `--strict-warnings` to catch ignored config keys, missing layout plugins, and unparsed Markdown labels.
- Markdown fences fail by default on v13-only diagram types and un-suffixed beta aliases to match GitHub and Zensical. Standalone `.mmd` files allow them (or pass `--allow-v13-only` for reference catalogs).
- Use `--format ascii` for instant terminal checks with zero browser or Puppeteer dependency.
- Inspect rendered SVG/PNG visually for clipping, crossings, contrast, light/dark legibility, and mobile width.

```bash
# Validate every fenced Mermaid block and .mmd file (fails on warnings too):
python3 -I ~/.agents/skills/diagrams-as-code/references/mermaid/scripts/check_mermaid.py --strict-warnings README.md docs/

# Terminal ASCII/Unicode preview:
python3 -I ~/.agents/skills/diagrams-as-code/references/mermaid/scripts/check_mermaid.py --format ascii diagram.mmd

# Standalone deterministic SVG export (pin npm:mermaid per project via mise):
mermaid render diagram.mmd --format svg --warnings > diagram.svg
```

### 4. Render cleanly in GitHub and Zensical

- **GitHub**: Ship inline `mermaid` fences for portable diagrams, and test the live version with a temporary `info` block if unsure.
- **Zensical**: Enable `pymdownx.superfences` custom fences in `zensical.toml` and see [features and rendering](references/features-and-rendering.md) for privacy, dark-mode notes, and CI tasks.
- **Fallback exports**: Rasterize v13 SVGs via Typst (`--format png --ppi 192`) instead of installing headless Chrome.

## Gotchas

- **Avoid bare `#` in `sequenceDiagram` labels**: Even in v13, `#` truncates silently with exit 0 (`Ticket #412` renders as `Ticket`), so write `Ticket 412`.
- **Wrap Markdown labels in backticks**: Outside diagrams where Markdown is always on, write ``A["`**bold**`"]`` or v13 emits `MARKDOWN_NOT_READ`.
- **Avoid raw HTML and `<br/>`**: v13 prints raw HTML literally (`HTML_NOT_RENDERED`), so use single-line `"Title (Detail)"` instead.
- **Optional layouts need plugins**: `layout: elk`, `layout: grid`, and `layout: tidy-tree` fall back with a warning unless their `@mermaid-js/layout-*` plugin is registered.
- **Legacy `mmdc` only for external `--configFile` exports**: `fmind/dot` installs `npm:mermaid` (>= 13, Node >= 20) globally and scaffolds `check:mermaid` in docs, Python, and Go starters. Reserve `~/.agents/themes/mermaid/fmind.json` for `mmdc`.

## Documentation

- [Core diagrams](references/catalog-core.md) (flowchart, swimlane, sequence, class, state, ER, git, journey, ZenUML, requirement)
- [Architecture and planning](references/catalog-architecture.md) (architecture, C4, block, kanban, gantt, timeline, mindmap, treeView, usecase, agentflow, eventmodeling)
- [Data, specs, and frameworks](references/catalog-data.md) (pie, quadrant, XY, sankey, treemap, radar, packet, venn, wardley, cynefin, ishikawa, railroad, json, yaml, info)
- [Features and rendering](references/features-and-rendering.md) (themes, layouts, plugins, CLI flags, Zensical, CI)
- [Mermaid syntax reference](https://mermaid.js.org/intro/syntax-reference.html)
- [Mermaid releases](https://github.com/mermaid-js/mermaid/releases)
- [typst](../typst.md) (composed illustrations)
- [likec4](../likec4.md) (opt-in interactive C4)
