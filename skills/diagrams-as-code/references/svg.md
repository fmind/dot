---
name: svg
description: "Author self-contained SVG logos, geometric marks, and banners."
---

# SVG Logos, Marks & Banners

Hand-authored, diffable `<svg>` files for geometric logos, marks (96 to 128 px), banners, and existing `.svg` assets.

Default to [Typst](typst.md) for new multi-column illustrations and concept diagrams at ~1/5 the token cost.

## Workflow

### 1. Keep SVG self-contained and accessible

- Apply customer branding (ask if missing, never mix), else use `~/.agents/DESIGN.md` tokens.
- Save banners and logos at `docs/assets/<name>.svg` (or `.github/assets/` in chezmoi repos).
- Preserve `role="img"`, `<title>`, and `<desc>` with zero `<script>`, `<foreignObject>`, inline handlers, or external CSS.
- Keep `viewBox` width at `96` to `128` for marks, `760` for README banners, or `600` to `960` for standalone diagrams.

### 2. Embed with a full-size link

- Wrap `<img>` in a relative full-size link (use a raw URL only when republished to registries) with the takeaway conclusion in `alt`.

```html
<a href="docs/assets/concept.svg">
  <img src="docs/assets/concept.svg" alt="Conclusion the reader should take away" width="760">
</a>
```

### 3. Validate and visually inspect

- Render to PNG via headless Chrome or [playwright](../../web-frontend/references/playwright.md) with JS and network disabled on both light (`#FFFFFF`) and dark (`#202124`) backgrounds.
- Inspect for valid XML, clipping, contrast (`>= 4.5:1`), and typos.

## Gotchas

- **Design for `<img>` sandboxing**: GitHub and docs strip scripts, external fonts and stylesheets, internal SVG `<a href>` links, and remote images.
- **Avoid unsafe SVG embeds**: Never use `<foreignObject>`, raster embeds, or base64 fonts.
- **SVG `<text>` never wraps**: Break lines manually and leave ~15% horizontal slack for wider fallback fonts, or outline banner typography.
- **Floor and contrast**: Keep live type >= 12px at 960px width with >= 4.5:1 contrast against actual fills.
