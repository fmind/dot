---
name: diagrams-as-code
description: "Create Typst, Mermaid, SVG diagrams and Altair/Matplotlib charts."
---

# Diagrams as Code

Use diagrams for boundaries, flows, lifecycles, and comparisons, falling back to tables or lists for non-spatial content.

Apply client branding (never mix) or `~/.agents/DESIGN.md` from [fmind/theme](https://github.com/fmind/theme/blob/main/DESIGN.md) and `~/.agents/themes/`, cutting chrome, gradients, and AI imagery.

## Routing and visual floor

- **Diagram defaults**: Answer one question per diagram with short plain labels, grouping larger flows into subgraphs and moving raw flags or IDs to a table.
- **Default tie-breaker**: Start with native [mermaid](references/mermaid.md) for GitHub Markdown, ADRs, and specs, and [typst](references/typst.md) for branded illustrations, cards, and PDFs.
- **Chart defaults**: Plot only for baselines or comparisons, using 15 to 18pt slide labels, `[DRAFT]` on unverified drafts, and a light scale plus winner highlight.
- **Render and inspect**: Keep editable sources and inspect PNG or SVG renders on both light and dark backgrounds.
- **Legibility floor**: Verify whitespace, >= 12px text, >= 8pt ticks, and >= 4.5:1 contrast.

## Task guides

<!-- guides:start -->

- [charts](references/charts.md): Plot quantitative data charts with Altair/vl-convert and Matplotlib: honest scales, CVD palettes, PNG/SVG.
- [mermaid](references/mermaid.md): Author and validate Mermaid diagrams across Markdown, GitHub, Zensical, and CLI renderers.
- [svg](references/svg.md): Author self-contained SVG logos, geometric marks, and banners.
- [typst](references/typst.md): Compose branded illustrations, concept diagrams, and cards in Typst stdlib with 2x PNG/SVG exports.

<!-- guides:end -->

## Documentation

- [write/doc](../write/references/doc/GUIDE.md)
- [docs/site](../docs/references/site.md)
- [docs/repository](../docs/references/repository/GUIDE.md)
- [web-frontend](../web-frontend/SKILL.md)
