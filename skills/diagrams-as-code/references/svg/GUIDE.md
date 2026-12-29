---
name: svg
description: "Author self-contained SVG logos, geometric marks, and live-text visual checks."
---

# SVG Illustration Standard

Hand-authored, diffable `<svg>` files for geometric logos, marks (96 to 128 px), and existing `.svg` assets.

Default to [Typst](../typst.md) for new multi-column illustrations at ~1/5 the token cost, referencing [Brain Framework's README](https://github.com/fmind/brain-framework) for sample views.

## Workflow

### 1. Pick one concept and configure the template

- Pick one concept per view and split crowded views instead of shrinking text.
- Apply customer branding (ask if missing, never mix), else use `~/.agents/DESIGN.md`.
- Copy [illustration.svg](templates/illustration.svg) into `docs/assets/<concept>.svg` (or `.github/assets/` in chezmoi repos), keeping its `DESIGN.md` `<style>` roles inside the light-safe card.
- Swap only hex values and font names for customer brands, preserving the 960px `viewBox` (600px for Google Docs per [write/doc](../../../write/references/doc/GUIDE.md)), `role="img"`, `<title>`, and `<desc>`.

### 2. Preserve existing layouts and add text equivalents

- Keep live-`<text>` SVGs on even grids with 34px chips and numbered flow badges when maintaining legacy multi-column diagrams.
- Use sentence-case headings, code font only for commands, paths, and fields, real source names, synthetic examples, and zero invented metrics.
- Put the full mechanism in `<desc>`, the takeaway conclusion in `alt`, and the standalone claim in surrounding prose.

### 3. Embed with a full-size link

- Wrap `<img>` in a relative full-size link (use a raw URL only when republished to PyPI or registries).

```html
<a href="docs/assets/concept.svg">
  <img src="docs/assets/concept.svg" alt="Conclusion the reader should take away" width="960">
</a>
```

### 4. Validate and visually inspect

- Run [check_svg.py](../../scripts/check_svg.py) for XML, a11y, 12px floor, and `<img>`-sandbox safety.
- Override the browser with `CHROME`, or fall back to [playwright](../../../web-frontend/references/playwright.md) with JS and network disabled.
- Pass `--width 600` for Google Docs SVGs and `--width 0` for 96 to 128px logos or marks, because `check_svg.py` defaults to `--width 960`.
- Inspect both brand-font and fallback-font renders for overflow, collisions, contrast, and typos.

```bash
python3 -I ~/.agents/skills/diagrams-as-code/scripts/check_svg.py docs/assets/*.svg --render "$(mktemp -d)"
python3 -I ~/.agents/skills/diagrams-as-code/scripts/check_svg.py docs/assets/doc.svg --width 600 --render "$(mktemp -d)"
python3 -I ~/.agents/skills/diagrams-as-code/scripts/check_svg.py docs/assets/logo.svg --width 0 --render "$(mktemp -d)"
```

## Gotchas

- **Design for `<img>` sandboxing**: GitHub and docs strip scripts, external fonts and stylesheets, internal SVG `<a href>` links, and remote images.
- **Avoid unsafe SVG embeds**: Never use `<foreignObject>`, raster embeds, or base64 fonts (wrap `<img>` in an outer HTML `<a href>` for clickable zoom).
- **Preview isolation is not sanitization**: `check_svg.py` blocks scripts and network in Chrome previews, not OS egress, so keep its Chrome flags paired.
- **SVG `<text>` never wraps**: Break lines manually and leave ~15% horizontal slack for wider fallback fonts.
- **Mask lines behind captions**: Place a canvas-colored `<rect>` under text instead of detouring paths.
- **Floor and contrast**: Keep type >= 12px (>= 9pt) at 960px width with >= 4.5:1 contrast against actual fills, letting the outer `<a href>` handle mobile zoom.
