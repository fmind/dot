---
name: diagrams-as-code
description: "Create Typst, D2, LikeC4, Mermaid, SVG diagrams, Altair/Matplotlib charts, VHS demos, visual variants."
---

# Diagrams as Code

Use diagrams for boundaries, flows, lifecycles, and comparisons, and fall back to tables or lists when content is non-spatial.

Keep visuals simple and pleasant by applying client branding (never mix) or `~/.agents/DESIGN.md` ([fmind/theme](https://github.com/fmind/theme/blob/main/DESIGN.md)) and `~/.agents/themes/`, cutting chrome, gradients, and AI imagery.

## Routing and visual floor

### Visual defaults

- **Diagram defaults**: Show the plain mental model in 3 to 5 soft-colored boxes (~10 to 15 words), or a dark-mode-safe framed mini C1/C2 card (`1px #9AA0A6` rounded `#FFFFFF` card: inputs -> grouped core -> outputs) for READMEs and briefs, moving raw flags to a table.
- **Chart defaults**: Plot charts only when a baseline or comparison adds decision value (`15` to `18pt` labels on slides, `[DRAFT]` on unverified drafts, light scale plus winner highlight).

### Guide selection and inspection

- **Pick a guide**: Use `typst` for default flows and cards, `charts` for Altair or Matplotlib, `mermaid` for GitHub, PRs, and Zensical, `d2` for routed graphs and C4, `likec4` for multi-container C4, `svg` for logos and marks, `recording` for VHS demos, and `variants` when the look is open.
- **Render and inspect**: Keep editable sources and inspect PNG or SVG renders directly for whitespace, `>= 12px` text, `>= 8pt` ticks, `>= 4.5:1` contrast, and light/dark legibility.

## Task guides

<!-- guides:start -->

- [charts](references/charts.md): Plot quantitative data charts with Altair/vl-convert and Matplotlib: honest scales, CVD palettes, PNG/SVG.
- [d2](references/d2.md): Author D2 diagram sources, standalone layouts, theming, and vector/raster exports.
- [likec4](references/likec4.md): Author opt-in LikeC4 C4 architecture models, validate in CI, and build interactive static explorers.
- [mermaid](references/mermaid.md): Author portable Mermaid diagrams in Markdown and GitHub: frontmatter config, validation, and rendering.
- [recording](references/recording/GUIDE.md): Record reproducible, isolated terminal demos with VHS (2.0+) and FFmpeg.
- [svg](references/svg/GUIDE.md): Author self-contained SVG logos, geometric marks, and live-text visual checks.
- [typst](references/typst.md): Compose branded illustrations, concept diagrams, and cards in Typst stdlib with 2x PNG/SVG exports.
- [variants](references/variants/GUIDE.md): Generate numbered logo, cover, or illustration variants with light/dark contact sheets.

<!-- guides:end -->

## Documentation

- [fmind/theme](https://github.com/fmind/theme) (each guide links its upstream tool docs and releases)
- Companion skills: [write/typst-deck](../write/references/typst-deck/GUIDE.md), [write/doc](../write/references/doc/GUIDE.md), [docs/site](../docs/references/site/GUIDE.md), [docs/repository](../docs/references/repository/GUIDE.md), [web-frontend](../web-frontend/SKILL.md).
