---
name: mockups
description: "Create 100% native editable 16:9 UI mockups and layout variants in Google Slides instead of Figma for fast team co-editing."
---

# Design UI Mockups in Google Slides

Build 100% native editable 16:9 product UI mockups in Google Slides when teammates lack Figma seats or need to co-edit screens directly.

Use [write/html](html/GUIDE.md) for clickable HTML prototypes, Figma for design systems, and [web-frontend](../../web-frontend/SKILL.md) for real browser apps.

## Core Principles

### Design and safety rules

- **Lean and co-editable**: Cover core screens with 2 to 3 synthetic rows per list and clear active and empty states.
- **100% native editable shapes**: Build flat shapes, pills, and bars instead of pasted screenshots.
- **Native typography defaults**: Default text boxes to Slides-native `Inter` and `Roboto Mono`.
- **Zero real or client data**: Use synthetic placeholder names, IDs, `@example.com` addresses, and metrics only.

## Workflow

### 1. Align on screens, variants, and Workspace target

- Lock the screen list (5 to 10 core screens), palette (project or customer `DESIGN.md`, or `~/.agents/DESIGN.md`), 1 to 2 variants, and Drive folder ID.
- Verify the active tenant with `gws auth status` and folder ACLs with `gws drive permissions list` before creating files.

### 2. Generate a flat 16:9 `.pptx` in isolated scratch

- Create a `077` temp dir with a cleanup trap, and confirm local SVG brand marks contain no external `href` or `url()` before rasterizing.
- Size the deck to `10 x 5.625 in` (`720 x 405 pt`) for 1:1 Slides font scaling, and clear `<a:effectRef idx="2">` on every shape with `make_flat`.

```bash
umask 077 && SCRATCH="$(mktemp -d)" && trap 'rm -rf "$SCRATCH"' EXIT
# optional SVG brand mark rasterization via native Typst:
printf '#set page(width: auto, height: auto, margin: 0pt, fill: none)\n#image("logo.svg")\n' | typst compile --format png --ppi 384 - "$SCRATCH/logo.png"
```

```python
from pptx.oxml.ns import qn


def make_flat(shape) -> None:
    shape.shadow.inherit = False
    style = shape._element.find(qn("p:style"))
    if style is not None and (eff := style.find(qn("a:effectRef"))) is not None:
        eff.set("idx", "0")
```

### 3. Upload privately as native Google Slides

- Upload via [`drive_upload.py`](../../gws/scripts/drive_upload.py) per [write/slides](slides/GUIDE.md) using `--target-mime application/vnd.google-apps.presentation` and `--dry-run --json` first.
- Check live `modifiedTime` via `gws drive files get` (`supportsAllDrives: true`) before updating an existing deck.
- Patch surgically via `gws slides presentations batchUpdate` after teammates edit in Slides instead of re-uploading a full `.pptx`.

### 4. Export PDF, render PNGs, and inspect every slide

- Export `slides.pdf` from `$SCRATCH` and render 2x PNGs with `pypdfium2`.
- Inspect every PNG for wrapping, clipping, alignment, and contrast (`>= 4.5:1` text, `>= 3:1` controls), then run `fmind-review-visuals` (plus `fmind-review-uiux` for complex flows).

```bash
(cd "$SCRATCH" && gws drive files export --params '{"fileId":"<FILE_ID>","mimeType":"application/pdf"}' --output slides.pdf)
uv run --no-project --exclude-newer '2 days' \
  --with pypdfium2 --with pillow python3 -P -c \
  'import pathlib, sys, pypdfium2 as pdfium; d = pathlib.Path(sys.argv[1]); doc = pdfium.PdfDocument(d / "slides.pdf"); [p.render(scale=2).to_pil().save(d / f"slide_{i:02d}.png") for i, p in enumerate(doc, 1)]; doc.close()' \
  "$SCRATCH"
```

### 5. Polish and hand off

- Fix clipped labels, misaligned inputs, or low-contrast pills, re-verify rendered slides, and share the link without widening Drive permissions.

## Gotchas

### Geometry and alignment

- **Use `10 x 5.625 in`**: Google Slides scales `13.333 x 7.5 in` imports down by `0.75x`, shrinking typography.
- **Left-align form inputs**: Rounded rectangles center text by default, so set `paragraph.alignment = PP_ALIGN.LEFT` inside inputs.

### Contrast and sharing

- **Pill contrast on tinted surfaces**: Set status pills on highlighted rows or tinted cards to `#FFFFFF` fill with a subtle border.
- **Keep Drive sharing tight**: Never widen ACLs without explicit approval.

## Documentation

### External docs

- [python-pptx docs](https://python-pptx.readthedocs.io/en/latest/)
- [Google Slides API](https://developers.google.com/workspace/slides/api/guides/presentations)

### Related deliverables

- [write/html](html/GUIDE.md)
- [write/slides](slides/GUIDE.md)
- [web-frontend](../../web-frontend/SKILL.md)

### Planning and visuals

- [draft](../../draft/SKILL.md)
- [humanize](../../humanize/SKILL.md)
- [diagrams-as-code](../../diagrams-as-code/SKILL.md)
