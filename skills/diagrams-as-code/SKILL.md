---
name: diagrams-as-code
description: "Create Typst, Mermaid, SVG diagrams, Altair/Matplotlib charts, VHS demos, visual variants."
---

# Diagrams as Code

Use diagrams for boundaries, flows, lifecycles, and comparisons, falling back to tables or lists for non-spatial content.

Apply client branding (never mix) or `~/.agents/DESIGN.md` from [fmind/theme](https://github.com/fmind/theme/blob/main/DESIGN.md) and `~/.agents/themes/`, cutting chrome, gradients, and AI imagery.

## Routing and visual floor

### Visual defaults

- **Diagram defaults**: Answer one question per diagram with short plain labels, grouping larger flows into subgraphs and moving raw flags or IDs to a table.
- **Mini C1/C2 cards**: Frame inputs -> grouped core -> outputs in a `1px #9AA0A6` rounded `#FFFFFF` card for READMEs and briefs so dark mode stays legible.
- **Chart defaults**: Plot only for baselines or comparisons, using 15 to 18pt slide labels, `[DRAFT]` on unverified drafts, and a light scale plus winner highlight.

### Guide selection, variants, and inspection

- **Default tie-breaker**: Start with native [mermaid](references/mermaid.md) for GitHub Markdown, ADRs, and specs, and [typst](references/typst.md) for branded illustrations, cards, and PDFs.
- **Visual variants**: Generate `vNN-<axis>.<ext>` options (default 6, one named axis each) in a scratch folder outside the repo, continuing numbers across rounds.
- **Variant cleanup**: Inspect transparent variants on `#FFFFFF` and `#202124` via browser or [playwright](../web-frontend/references/playwright.md).
- Copy the winning variant into the repo under its real name and delete the scratch folder.
- **Render and inspect**: Keep editable sources and inspect PNG or SVG renders for whitespace, >= 12px text, >= 8pt ticks, >= 4.5:1 contrast, and light/dark legibility.

## Task guides

<!-- guides:start -->

- [charts](references/charts.md): Plot quantitative data charts with Altair/vl-convert and Matplotlib: honest scales, CVD palettes, PNG/SVG.
- [mermaid](references/mermaid.md): Author and validate Mermaid diagrams across Markdown, GitHub, Zensical, and CLI renderers.
- [recording](references/recording/GUIDE.md): Record reproducible, isolated terminal demos with VHS and FFmpeg.
- [svg](references/svg/GUIDE.md): Author self-contained SVG logos, geometric marks, and live-text visual checks.
- [typst](references/typst.md): Compose branded illustrations, concept diagrams, and cards in Typst stdlib with 2x PNG/SVG exports.

<!-- guides:end -->

## Documentation

- [write/doc](../write/references/doc/GUIDE.md)
- [docs/site](../docs/references/site/GUIDE.md)
- [docs/repository](../docs/references/repository/GUIDE.md)
- [web-frontend](../web-frontend/SKILL.md)
