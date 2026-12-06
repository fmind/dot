---
name: svg
description: "Author self-contained SVG logos, geometric marks, and live-text visual checks."
---

# SVG Illustration Standard

Hand-authored, diffable `<svg>` files for geometric logos/marks (`96–128 px`), existing `.svg` assets, or when a small live-`<text>` vector file is explicitly required. Default to [Typst](../typst.md) for new multi-column composed illustrations at ~1/5 the token cost ([Brain Framework's README](https://github.com/fmind/brain-framework) shows reference loop, before/after, and vocabulary views). [Diagrams as code](../../SKILL.md) owns format selection.

## Workflow

1. **Pick one concept**: loop, before/after, mapping, boundary, or layers, keeping 3 to 5 plain boxes per view (split instead of shrinking, with one diagram per core concept).
1. **Apply the brand**: use customer branding when applicable (ask if missing, and never guess or mix brands), else `~/.agents/DESIGN.md`.
1. **Copy [illustration.svg](templates/illustration.svg)**: place in `docs/assets/<concept>.svg` (or dot-prefixed `.github/assets/` in chezmoi repos). Its `<style>` maps `DESIGN.md` roles (`chip`, `box`, `tile`, `config`, `err`, `step`, `flow`, `arrowhead`, `mask`, `label`, `muted`) inside a `#FFFFFF` card with `#9AA0A6` border for dark-mode legibility. Swap only hex values and font names for customer brands, and preserve the 960px `viewBox` (600px for Google Docs per [write/doc](../../../write/references/doc/GUIDE.md)), `role="img"`, `<title>`, and `<desc>`.
1. **Compose on the grid**: columns at `x=32, 320, 704` (64px gutters) or even 2/3-column splits, 34px chips stepping by 42, numbered flow badges, sentence-case headings, code font only for commands/paths/fields, real source names, synthetic examples, and zero invented metrics.
1. **Provide text equivalents**: full mechanism in `<desc>`, conclusion in `alt`, and standalone claim in surrounding prose.
1. **Embed wrapped in a full-size link** (relative path, or raw URL only when republished to PyPI/registries):

   ```html
   <a href="docs/assets/concept.svg">
     <img src="docs/assets/concept.svg" alt="Conclusion the reader should take away" width="960">
   </a>
   ```

1. **Validate and inspect**: run [check_svg.py](scripts/check_svg.py) (`CHROME` overrides the browser, or fall back to [playwright](../../../web-frontend/references/playwright.md) with JS and network off) to verify XML, a11y, 12px floor, and `<img>`-sandbox safety, then visually inspect both brand-font and fallback-font renders for overflow, collisions, contrast, and typos:

   ```bash
   python3 -I ~/.agents/skills/diagrams-as-code/references/svg/scripts/check_svg.py docs/assets/*.svg --render "$(mktemp -d)"
   ```

## Gotchas

- **SVG `<text>` never wraps**: break lines manually and leave ~15% horizontal slack for wider fallback fonts.
- **Design for `<img>` sandboxing**: GitHub and docs strip scripts, external fonts/stylesheets, internal SVG `<a href>` links, and remote images. Never use `<foreignObject>`, raster embeds, or base64 fonts (wrap `<img>` in an outer HTML `<a href>` for clickable zoom).
- **Preview isolation is not sanitization**: `check_svg.py` blocks scripts and network in Chrome previews, not OS egress. Keep its Chrome flags paired.
- **Mask lines behind captions**: place a canvas-colored `<rect>` under text instead of detouring paths.
- **Floor and contrast**: keep type ≥12px (`>= 9pt`) at 960px width with ≥4.5:1 contrast against actual fills. The outer HTML `<a href>` link handles mobile zoom.

## Documentation

- [MDN SVG reference](https://developer.mozilla.org/en-US/docs/Web/SVG) · [Complex images](https://www.w3.org/WAI/tutorials/images/complex/)
- Companions: [variants](../variants/GUIDE.md) (exploration rounds), [docs/repository](../../../docs/references/repository/GUIDE.md) (README journey), [mermaid](../mermaid.md) (technical diagrams).
