---
name: mockups
description: "Create 100% native editable 16:9 UI mockups and layout variants in Google Slides instead of Figma for fast team co-editing."
---

# Design UI Mockups in Google Slides

Build 100% native editable 16:9 product UI mockups in Google Slides (via `python-pptx` and [write/slides](../slides/GUIDE.md)) when teammates lack Figma seats or need to co-edit screens directly.

Use [write/html](../html/GUIDE.md) for clickable offline HTML prototypes, Figma for design-system libraries, and [web-frontend](../../../web-frontend/SKILL.md) for real browser apps.

## Core Principles

- **Lean and co-editable**: Design core user-flow screens (dashboards, tables, details, forms, modals, settings) with 2 to 3 synthetic rows per list and clear active and empty states, cutting decorative chrome so stakeholders can edit copy and move cards directly in Slides.
- **100% native editable shapes**: Never paste full-screen screenshots or flattened renders, using flat shapes, native text boxes (project `DESIGN.md` or `~/.agents/DESIGN.md`, defaulting to Slides-native `Inter` plus `Roboto Mono`), native pills, and native bars, with high-DPI PNGs reserved for crisp brand marks.
- **Zero real or client data**: Use 100% synthetic placeholder names, IDs, `@example.com` addresses, and metrics.

## Workflow

### 1. Align on screens, variants, and Workspace target

- Lock the screen list (5 to 10 core screens plus modals and forms), palette (project `DESIGN.md`, customer brand tokens, or `~/.agents/DESIGN.md`, never mixing brands), 1 to 2 layout variants, and Drive folder ID.
- Verify the active tenant (`gws auth status`) and folder ACLs (`gws drive permissions list`) before creating files.

### 2. Generate a flat 16:9 `.pptx` in isolated scratch

- Create a `077` temp dir with a cleanup trap, and if embedding a local SVG brand mark, confirm it has no external `href` or `url()` references before rasterizing.
- Size the `python-pptx` deck to `10 x 5.625 in` (`720 x 405 pt`) for 1:1 Google Slides font scaling, and strip default shadows on every shape with `make_flat` ([pptx-snippets](references/pptx-snippets.md)).

```bash
umask 077 && SCRATCH="$(mktemp -d)" && trap 'rm -rf "$SCRATCH"' EXIT
# optional SVG brand mark rasterization via native Typst (verify no external href/url() first):
printf '#set page(width: auto, height: auto, margin: 0pt, fill: none)\n#image("logo.svg")\n' | typst compile --format png --ppi 384 - "$SCRATCH/logo.png"
```

### 3. Upload privately as native Google Slides

- Follow [write/slides](../slides/GUIDE.md) using [`drive_upload.py`](../../../gws/scripts/drive_upload.py) (`--target-mime application/vnd.google-apps.presentation`, `--dry-run --json` first).
- Check live `modifiedTime` via `gws drive files get` (`supportsAllDrives: true`) before updating an existing deck.
- Once teammates edit in Slides, patch surgically via `gws slides presentations batchUpdate` or upload a sibling version instead of re-uploading a full `.pptx`.

### 4. Export PDF, render PNGs, and inspect every slide

- Export `slides.pdf` from `$SCRATCH` and render 2x PNGs with `pypdfium2` ([pptx-snippets](references/pptx-snippets.md)).
- Inspect every PNG for wrapping, clipping, alignment, and contrast (`>= 4.5:1` text, `>= 3:1` controls), then run `fmind-review-visuals` (plus `fmind-review-uiux` for complex product flows) before sharing.

### 5. Polish and hand off

- Fix clipped labels, misaligned inputs, or low-contrast pills, re-verify rendered slides, and share the link without widening Drive permissions.

## Gotchas

### Geometry and alignment

- **Use `10 x 5.625 in` (`9144000 x 5143500 EMU`)**: Google Slides scales `13.333 x 7.5 in` imports down by `0.75x`, shrinking typography.
- **Rounded-rectangle text centers by default**: Set `paragraph.alignment = PP_ALIGN.LEFT` on every paragraph inside form-input shapes.

### Contrast and sharing

- **Pill contrast on tinted surfaces**: Set status pills on highlighted rows or tinted cards to `#FFFFFF` fill with a subtle border.
- **Keep Drive sharing tight**: Never widen ACLs without explicit approval.

## Documentation

- [python-pptx snippets](references/pptx-snippets.md)
- [python-pptx docs](https://python-pptx.readthedocs.io/en/latest/)
- [Google Slides API](https://developers.google.com/workspace/slides/api/guides/presentations)
- Companion skills: [write/html](../html/GUIDE.md), [write/slides](../slides/GUIDE.md), [web-frontend](../../../web-frontend/SKILL.md), [draft](../../../draft/SKILL.md), [humanize](../../../humanize/SKILL.md), [diagrams-as-code](../../../diagrams-as-code/SKILL.md).
