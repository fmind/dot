---
name: diagrams-as-code
description: "Create Typst, LikeC4, Mermaid, SVG diagrams, Altair/Matplotlib charts, VHS demos, visual variants."
---

# Diagrams as Code

Use diagrams for boundaries, flows, lifecycles, and comparisons, falling back to tables or lists for non-spatial content.

Keep visuals simple by applying client branding (never mix) or `~/.agents/DESIGN.md` from [fmind/theme](https://github.com/fmind/theme/blob/main/DESIGN.md) and `~/.agents/themes/`, cutting chrome, gradients, and AI imagery.

## Routing and visual floor

### Visual defaults

- **Diagram defaults**: Answer one question per diagram with short plain labels, grouping larger flows into subgraphs and moving raw flags or IDs to a table.
- **Mini C1/C2 cards**: Frame inputs -> grouped core -> outputs in a `1px #9AA0A6` rounded `#FFFFFF` card for READMEs and briefs so dark mode stays legible.
- **Chart defaults**: Plot charts only when a baseline or comparison adds decision value, using 15 to 18pt slide labels, `[DRAFT]` on unverified drafts, and a light scale plus winner highlight.

### Guide selection and inspection

- **Default tie-breaker**: Start with native [mermaid](references/mermaid/GUIDE.md) for GitHub Markdown, ADRs, and specs, [typst](references/typst.md) for branded illustrations, cards, and PDFs, and opt-in [likec4](references/likec4.md) only on demand for interactive multi-container C4 models.
- **Render and inspect**: Keep editable sources and inspect PNG or SVG renders for whitespace, >= 12px text, >= 8pt ticks, >= 4.5:1 contrast, and light/dark legibility.

## Task guides

<!-- guides:start -->

- [charts](references/charts.md): Plot quantitative data charts with Altair/vl-convert and Matplotlib: honest scales, CVD palettes, PNG/SVG.
- [likec4](references/likec4.md): Author opt-in LikeC4 C4 architecture models, validate in CI, and build interactive static explorers.
- [mermaid](references/mermaid/GUIDE.md): Author and validate Mermaid diagrams across Markdown, GitHub, Zensical, and CLI renderers.
- [recording](references/recording/GUIDE.md): Record reproducible, isolated terminal demos with VHS and FFmpeg.
- [svg](references/svg/GUIDE.md): Author self-contained SVG logos, geometric marks, and live-text visual checks.
- [typst](references/typst.md): Compose branded illustrations, concept diagrams, and cards in Typst stdlib with 2x PNG/SVG exports.
- [variants](references/variants/GUIDE.md): Generate numbered logo, cover, or illustration variants with light/dark contact sheets.

<!-- guides:end -->

## Documentation

- [fmind/theme](https://github.com/fmind/theme) (each guide links its upstream tool docs and releases)
- [write/doc](../write/references/doc/GUIDE.md)
- [docs/site](../docs/references/site/GUIDE.md)
- [docs/repository](../docs/references/repository/GUIDE.md)
- [web-frontend](../web-frontend/SKILL.md)
