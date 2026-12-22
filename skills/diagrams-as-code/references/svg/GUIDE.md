---
name: svg
description: "Author self-contained SVG logos, geometric marks, and live-text visual checks."
---

# SVG Illustration Standard

Hand-authored, diffable `<svg>` files for geometric logos and marks (96 to 128 px), existing `.svg` assets, or cases requiring a small live-`<text>` vector file.

Default to [Typst](../typst.md) for new multi-column composed illustrations at ~1/5 the token cost, referencing [Brain Framework's README](https://github.com/fmind/brain-framework) for sample views, while [diagrams-as-code](../../SKILL.md) owns format selection.

## Workflow

### 1. Pick one concept and apply the brand

- Pick one concept per view (loop, before/after, mapping, boundary, or layers) and split crowded views instead of shrinking text.
- Apply customer branding when applicable (ask if missing, and never guess or mix brands), otherwise use `~/.agents/DESIGN.md`.

### 2. Copy and configure the template

- Copy [illustration.svg](templates/illustration.svg) into `docs/assets/<concept>.svg` (or dot-prefixed `.github/assets/` in chezmoi repos).
- Keep its `<style>` mapping of `DESIGN.md` roles (`chip`, `box`, `tile`, `config`, `err`, `step`, `flow`, `arrowhead`, `mask`, `label`, `muted`) inside a `#FFFFFF` card with `#9AA0A6` border for dark-mode legibility.
- Swap only hex values and font names for customer brands, and preserve the 960px `viewBox` (600px for Google Docs per [write/doc](../../../write/references/doc/GUIDE.md)), `role="img"`, `<title>`, and `<desc>`.

### 3. Compose on the grid and add text equivalents

- Align columns at `x=32, 320, 704` (64px gutters) or even 2/3-column splits, stepping 34px chips by 42 with numbered flow badges.
- Use sentence-case headings, code font only for commands, paths, and fields, real source names, synthetic examples, and zero invented metrics.
- Put the full mechanism in `<desc>`, the takeaway conclusion in `alt`, and the standalone claim in surrounding prose.

### 4. Embed with a full-size link

- Wrap the `<img>` in a relative full-size link (use a raw URL only when republished to PyPI or registries).

```html
<a href="docs/assets/concept.svg">
  <img src="docs/assets/concept.svg" alt="Conclusion the reader should take away" width="960">
</a>
```

### 5. Validate and visually inspect

- Run [check_svg.py](scripts/check_svg.py) to verify XML, a11y, the 12px floor, and `<img>`-sandbox safety (`CHROME` overrides the browser, or fall back to [playwright](../../../web-frontend/references/playwright.md) with JS and network off).
- Override `--width` for non-960px assets because `check_svg.py` defaults to `--width 960`: pass `--width 600` for Google Docs SVGs and `--width 0` for 96 to 128px logos or marks.
- Visually inspect both brand-font and fallback-font renders for overflow, collisions, contrast, and typos.

```bash
python3 -I ~/.agents/skills/diagrams-as-code/references/svg/scripts/check_svg.py docs/assets/*.svg --render "$(mktemp -d)"
# Google Docs SVGs (600px viewBox):
python3 -I ~/.agents/skills/diagrams-as-code/references/svg/scripts/check_svg.py docs/assets/doc.svg --width 600 --render "$(mktemp -d)"
# Logos and geometric marks (skip 960px width check):
python3 -I ~/.agents/skills/diagrams-as-code/references/svg/scripts/check_svg.py docs/assets/logo.svg --width 0 --render "$(mktemp -d)"
```

## Gotchas

### Sandboxing and security

- **Design for `<img>` sandboxing**: GitHub and docs strip scripts, external fonts and stylesheets, internal SVG `<a href>` links, and remote images.
- **Avoid unsafe SVG embeds**: Never use `<foreignObject>`, raster embeds, or base64 fonts (wrap `<img>` in an outer HTML `<a href>` for clickable zoom).
- **Preview isolation is not sanitization**: `check_svg.py` blocks scripts and network in Chrome previews, not OS egress, so keep its Chrome flags paired.

### Layout and legibility

- **SVG `<text>` never wraps**: Break lines manually and leave ~15% horizontal slack for wider fallback fonts.
- **Mask lines behind captions**: Place a canvas-colored `<rect>` under text instead of detouring paths.
- **Floor and contrast**: Keep type >= 12px (>= 9pt) at 960px width with >= 4.5:1 contrast against actual fills, letting the outer `<a href>` handle mobile zoom.

## Documentation

- [MDN SVG reference](https://developer.mozilla.org/en-US/docs/Web/SVG)
- [Complex images](https://www.w3.org/WAI/tutorials/images/complex/)
- [variants](../variants/GUIDE.md) (exploration rounds)
- [docs/repository](../../../docs/references/repository/GUIDE.md) (README journey)
- [mermaid](../mermaid/GUIDE.md) (technical diagrams)
