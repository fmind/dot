---
name: design
description: "Create 100% native editable 16:9 UI mockups and layout variants in Google Slides instead of Figma for fast team co-editing."
license: MIT
metadata:
  kind: task
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/design
  created: "2026-12-08"
  updated: "2026-12-09"
---

# Design UI Mockups in Google Slides

Build clean, 100% native editable product UI mockups directly in 16:9 Google Slides (via `python-pptx` and [write/slides](../write/references/slides/GUIDE.md)) instead of Figma when teammates lack Figma seats or need to align quickly on screens, information architecture, and user flows. Reserve Figma for interactive prototypes or design-system libraries, and use [web-frontend](../web-frontend/SKILL.md) when building real browser code.

## Core Principles

1. **Lean and easy for teammates to edit**: Design representative screens (dashboards, lists/tables, detail pages, forms, modals, settings) around the primary user flow with minimal synthetic data (2 to 3 rows per table or list, clear labels, and realistic active/empty states). Cut decorative chrome, niche edge-case banners, and redundant micro-labels so stakeholders can rename fields, edit copy, and move cards directly in Slides.
1. **100% native editable shapes**: Never paste full-screen screenshots or flattened renders. Build flat shapes, native text boxes (following project `DESIGN.md` or `~/.agents/DESIGN.md` typography, defaulting to Slides-native `Inter` + `Roboto Mono`), native pills/badges, and native bar/progress bars; embed high-DPI PNGs only for crisp brand marks.
1. **Zero real or client data**: Use 100% synthetic placeholder names, IDs, `@example.com` addresses, and metrics in every mockup.

## Workflow

1. **Align on screens, variants, and Workspace target**: Lock the screen list (5 to 10 core screens plus key modals/forms), palette (project `DESIGN.md`, customer brand tokens, or `~/.agents/DESIGN.md`, never mixing Fmind and client branding), 1 to 2 layout variants, and target Drive folder ID. Verify the active Workspace tenant (`gws auth status`) and check folder ACLs (`gws drive permissions list`) before creating files.
1. **Generate a flat 16:9 `.pptx` in isolated scratch**: Create a private temp directory with cleanup trap (`umask 077; SCRATCH="$(mktemp -d)"; trap 'rm -rf "$SCRATCH"' EXIT`). If embedding a vector brand mark, inspect the local SVG to confirm it has no external `href`/`url()` references before rasterizing (`magick -background none -density 400 logo.svg "$SCRATCH/logo.png"`, or `rsvg-convert` if ImageMagick is absent). Build the deck with a PEP 723 `python-pptx` script sized to `10 x 5.625 in` (`720 x 405 pt`, matching Google Slides' native 16:9 canvas with 1:1 font scaling) and strip default theme shadows on every shape:

   ```python
   from pptx.oxml.ns import qn

   def make_flat(shape):
       shape.shadow.inherit = False
       style = shape._element.find(qn("p:style"))
       if style is not None and (eff := style.find(qn("a:effectRef"))) is not None:
           eff.set("idx", "0")
   ```

1. **Upload privately as native Google Slides**: Preview first with `--dry-run --json`, then upload via [`drive_upload.py`](../gws/scripts/drive_upload.py) (`--target-mime application/vnd.google-apps.presentation`):

   ```bash
   python3 -I ~/.agents/skills/gws/scripts/drive_upload.py "$SCRATCH/mockups.pptx" \
     --drive-folder "<FOLDER_ID>" --name "<Title>" \
     --target-mime application/vnd.google-apps.presentation --dry-run --json
   ```

   Before updating an existing deck with `--file-id <FILE_ID>`, check live `modifiedTime` via `gws drive files get` (`supportsAllDrives: true`). Never overwrite live teammate edits with a full `.pptx` re-upload: once collaborators are editing directly in Slides, patch surgically via `gws slides presentations batchUpdate` ([write/slides](../write/references/slides/GUIDE.md)) or upload a new sibling version.
1. **Export PDF, render PNGs, and review every slide**: Export the uploaded deck from `$SCRATCH` (no ancestor `.env` files) and render every slide to PNG using `pypdfium2` + `pillow` (permissive license, passing `"$SCRATCH"` via `sys.argv[1]`):

   ```bash
   (cd "$SCRATCH" && gws drive files export --params '{"fileId":"<FILE_ID>","mimeType":"application/pdf"}' --output slides.pdf)
   UV_MALWARE_CHECK=1 uv run --preview-features malware-check --no-project --exclude-newer '2 days' \
     --with pypdfium2 --with pillow python3 -P -c \
     'import pathlib, sys, pypdfium2 as pdfium; d = pathlib.Path(sys.argv[1]); doc = pdfium.PdfDocument(d / "slides.pdf"); [p.render(scale=2).to_pil().save(d / f"slide_{i:02d}.png") for i, p in enumerate(doc, 1)]; doc.close()' \
     "$SCRATCH"
   ```

   Inspect every PNG for wrapping, clipping, alignment, and contrast (`>= 4.5:1` text, `>= 3:1` controls), and run `fmind-review-visuals` (plus `fmind-review-uiux` for complex product flows) before sharing.
1. **Polish and hand off**: Fix clipped labels, misaligned inputs, or low-contrast pills, re-verify rendered slides, and hand off the Slides link without widening Drive sharing permissions.

## Gotchas

- **Strip both `shadow.inherit` and `<a:effectRef>`**: `shape.shadow.inherit = False` alone leaves `<a:effectRef idx="2">` in `<p:style>`, so Google Slides still renders dated drop shadows unless `idx` is set to `"0"`.
- **Use `10 x 5.625 in` for 1:1 point sizes**: Google Slides imports `13.333 x 7.5 in` decks scaled down by `0.75x`, shrinking typography; `10 x 5.625 in` (`9144000 x 5143500 EMU`) preserves exact `Pt(...)` sizes.
- **Rounded-rectangle text centers by default**: Explicitly set `paragraph.alignment = PP_ALIGN.LEFT` on every paragraph inside form-input shapes so inputs stay left-aligned on import.
- **Badge and pill contrast on tinted surfaces**: On highlighted rows, active navigation items, or tinted callout cards, set status pills to `#FFFFFF` fill with a subtle border so text stays legible.
- **Keep `gws drive files export --output` relative inside `$SCRATCH`**: Run the export from `$SCRATCH` with a relative filename (`slides.pdf`) to satisfy `gws` path validation and stay free of project `.env` files.
- **Check Drive sharing and labels**: Follow workspace security policies before sharing externally; never widen ACLs without explicit approval.

## Documentation

- [python-pptx documentation](https://python-pptx.readthedocs.io/en/latest/) · [Google Slides API](https://developers.google.com/workspace/slides/api/guides/presentations)
- Companion skills: [write/slides](../write/references/slides/GUIDE.md) (Drive upload and `batchUpdate` recipes), [web-frontend](../web-frontend/SKILL.md) (browser UI code), [draft](../draft/SKILL.md) (draft-first workflow), [humanize](../humanize/SKILL.md) (clear UI copy), [diagrams-as-code](../diagrams-as-code/SKILL.md) (embedded diagrams).
