# Google Slides API and `python-pptx` Recipes

Schema-verified `gws slides` payloads and a private-image `python-pptx` starter.

Run all `gws` commands from a private `.env`-free `$SCRATCH` directory.

## 1. Template Copy and Safe `replaceAllText`

Copy the brand master into `<FOLDER_ID>` (overrides source ACLs), fetch `revisionId`, dry-run, then patch:

```bash
set -euo pipefail
NEW_ID="$(gws drive files copy \
  --params "$(jq -n --arg id "$TEMPLATE_ID" '{fileId:$id,supportsAllDrives:true,fields:"id"}')" \
  --json "$(jq -n --arg name "$TITLE" --arg f "$FOLDER_ID" '{name:$name,parents:[$f]}')" \
  --format json | jq -er '.id')"

REV_ID="$(gws slides presentations get \
  --params "$(jq -n --arg id "$NEW_ID" '{presentationId:$id,fields:"revisionId"}')" \
  --format json | jq -er '.revisionId')"

gws slides presentations batchUpdate \
  --params "$(jq -n --arg id "$NEW_ID" '{presentationId:$id}')" \
  --json "$(jq -n --arg rev "$REV_ID" '{
    writeControl: {requiredRevisionId: $rev},
    requests: [
      {replaceAllText: {containsText: {text: "{{TITLE}}", matchCase: true}, replaceText: "Q4 Architecture Review"}}
    ]
  }')" --dry-run
```

## 2. Native `createSlide` and `createShape` Skeleton

Use deterministic `objectId` values (`5` to `50` chars, starting with `[a-zA-Z0-9_]`) and EMU (`1 pt = 12700 EMU`, 16:9 canvas is `9144000 x 5143500 EMU`):

```json
{
  "requests": [
    {
      "createSlide": {
        "objectId": "slide_01_cover",
        "insertionIndex": 0,
        "slideLayoutReference": { "predefinedLayout": "BLANK" }
      }
    },
    {
      "createShape": {
        "objectId": "shape_01_title",
        "shapeType": "TEXT_BOX",
        "elementProperties": {
          "pageObjectId": "slide_01_cover",
          "size": {
            "width": { "magnitude": 7620000, "unit": "EMU" },
            "height": { "magnitude": 635000, "unit": "EMU" }
          },
          "transform": { "scaleX": 1, "scaleY": 1, "translateX": 762000, "translateY": 508000, "unit": "EMU" }
        }
      }
    },
    { "insertText": { "objectId": "shape_01_title", "insertionIndex": 0, "text": "Adopt European Search" } }
  ]
}
```

## 3. Private Images via `python-pptx` and Drive Import

Never expose local PNGs on public URLs for `createImage`.

Build an editable 16:9 `.pptx` locally with `python-pptx` and import privately via [`drive_upload.py`](../../../../gws/scripts/drive_upload.py):

```bash
uv run --no-project \
  --exclude-newer '2 days' --with 'python-pptx==<version>' python3 build_deck.py
```

```python
from pathlib import Path
from pptx import Presentation
from pptx.dml.color import RGBColor
from pptx.util import Inches, Pt

prs = Presentation()
prs.slide_width, prs.slide_height = Inches(10), Inches(5.625)
slide = prs.slides.add_slide(prs.slide_layouts[6])  # Blank layout

title = slide.shapes.add_textbox(Inches(0.6), Inches(0.4), Inches(8.8), Inches(0.6)).text_frame
run = title.paragraphs[0].add_run()
run.text = "Architecture overview"
run.font.size, run.font.bold, run.font.color.rgb = Pt(24), True, RGBColor(0x17, 0x4E, 0xA6)

slide.shapes.add_picture(str(Path("diagram.png")), Inches(0.6), Inches(1.3), width=Inches(8.8))
slide.notes_slide.notes_text_frame.text = "Source: internal architecture review."
prs.save("deck.pptx")
```

Upload with `--dry-run` first, then omit `--dry-run`:

```bash
python3 -I ~/.agents/skills/gws/scripts/drive_upload.py "$SCRATCH/deck.pptx" \
  --drive-folder "<FOLDER_ID>" --name "<Title>" \
  --target-mime application/vnd.google-apps.presentation --dry-run --json
```

## 4. Check Skipped Slides Before PDF Export

`drive.files.export` (`application/pdf`) includes skipped slides.

Inspect `isSkipped` before emailing an exported PDF:

```bash
gws slides presentations get \
  --params "$(jq -n --arg id "$PRES_ID" '{presentationId:$id,fields:"slides(objectId,slideProperties/isSkipped)"}')" \
  --format json | jq '[.slides | to_entries[] | select(.value.slideProperties.isSkipped == true) | .key + 1]'
```

## Documentation

- [Slides `presentations.batchUpdate`](https://developers.google.com/workspace/slides/api/reference/rest/v1/presentations/batchUpdate)
- [python-pptx docs](https://python-pptx.readthedocs.io/en/latest/)
