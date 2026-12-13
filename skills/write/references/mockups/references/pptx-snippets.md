# `python-pptx` and PDF Render Snippets

Supporting snippets for [Design UI Mockups in Google Slides](../GUIDE.md).

## Strip Default Theme Shadows (`make_flat`)

`shape.shadow.inherit = False` alone leaves `<a:effectRef idx="2">` in `<p:style>`, so Google Slides renders drop shadows unless `idx` is cleared:

```python
from pptx.oxml.ns import qn


def make_flat(shape) -> None:
    shape.shadow.inherit = False
    style = shape._element.find(qn("p:style"))
    if style is not None and (eff := style.find(qn("a:effectRef"))) is not None:
        eff.set("idx", "0")
```

## Export PDF and Render Every Slide to PNG

Run `gws` from `$SCRATCH` with a relative output filename (`slides.pdf`) and pass `"$SCRATCH"` via `sys.argv[1]`:

```bash
(cd "$SCRATCH" && gws drive files export --params '{"fileId":"<FILE_ID>","mimeType":"application/pdf"}' --output slides.pdf)
UV_MALWARE_CHECK=1 uv run --preview-features malware-check --no-project --exclude-newer '2 days' \
  --with pypdfium2 --with pillow python3 -P -c \
  'import pathlib, sys, pypdfium2 as pdfium; d = pathlib.Path(sys.argv[1]); doc = pdfium.PdfDocument(d / "slides.pdf"); [p.render(scale=2).to_pil().save(d / f"slide_{i:02d}.png") for i, p in enumerate(doc, 1)]; doc.close()' \
  "$SCRATCH"
```
