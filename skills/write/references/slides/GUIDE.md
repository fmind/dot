---
name: slides
description: "Create or update native editable Google Slides via gws slides and Drive upload."
---

# Write Google Slides

Build and update native editable Google Slides via [gws](../../../gws/SKILL.md) (`gws slides`) and [`drive_upload.py`](../../../gws/scripts/drive_upload.py).

Follow [write](../../SKILL.md#moving-from-draft-to-write) when moving from an approved [draft](../../../draft/SKILL.md), [humanize](../../../humanize/SKILL.md) ([slide examples](../../../humanize/references/examples/slides.md)) for narrative and soft-pastel slide grammar, [recipes.md](references/recipes.md) for `batchUpdate` and `python-pptx` snippets, and [write/typst-deck](../typst-deck/GUIDE.md) for pixel-perfect Typst PDF/Retina decks.

## Authoring Paths

- **Client template copy + `replaceAllText` (preferred when a brand master exists)**: Copy via `gws drive files copy` with explicit `parents: ["<FOLDER_ID>"]` (overrides source ACLs), then patch placeholders via `gws slides presentations batchUpdate` ([recipes.md](references/recipes.md)).
- **Native Slides API (`presentations.create` + `batchUpdate`)**: Create a deck (`gws slides presentations create`), move it to `<FOLDER_ID>`, delete the default slide, apply `batchUpdate` requests (`createSlide`, `createShape`, `insertText`, `updateTextStyle`), and read back slide count ([recipes.md](references/recipes.md)).
- **Private local images (`python-pptx` -> Slides)**: Because `gws slides` `createImage` needs a public HTTPS URL and private figures must never be published, build an editable `.pptx` with `UV_MALWARE_CHECK=1 uv run --preview-features malware-check --no-project --with 'python-pptx==<version>'` and convert privately via [`drive_upload.py`](../../../gws/scripts/drive_upload.py) (`--target-mime application/vnd.google-apps.presentation`, [recipes.md](references/recipes.md)).

## Workflow

### 1. Isolate scratch and verify auth

- Follow [gws](../../../gws/SKILL.md#workflow) and [write](../../SKILL.md#moving-from-draft-to-write) using a `077` scratch dir, verifying `gws auth status`, folder or template IDs with `supportsAllDrives: true`, and live `modifiedTime` paired with `writeControl.requiredRevisionId` on `batchUpdate`.

```bash
umask 077 && SCRATCH="$(mktemp -d)"
```

### 2. Build or patch with dry-run first

- Inspect `gws slides presentations batchUpdate --dry-run` before mutating.
- Keep `presentationId` in `--params` and `requests` in `--json`, setting `writeControl.requiredRevisionId` whenever editing an existing deck.

### 3. Verify visually and read back

- Confirm slide count via `gws slides presentations get`, then export a PDF preview via `gws drive files export` (`mimeType: application/pdf`) or fetch slide thumbnails (`presentations.pages.getThumbnail`).
- Inspect rendered frames visually, then run `fmind-review-visuals` plus the [humanize pre-send gate](../../../humanize/SKILL.md#pre-send-gate).

```bash
gws slides presentations get --params '{"presentationId":"<ID>","fields":"presentationId,title,slides(objectId)"}'
```

### 4. Hand off

- Return `[<Title>](https://docs.google.com/presentation/d/<ID>/edit)` and never widen Drive sharing without explicit approval.

## Gotchas

### Privacy and access control

- **No public URLs for `createImage`**: Never make Drive images public just to call `createImage`, importing via `.pptx` and `drive_upload.py` instead.
- **Template ACLs**: `drive.files.copy` inherits destination `parents` ACLs, so verify them with `gws drive permissions list`.

### API geometry and IDs

- **EMU geometry**: Express Slides API geometry in EMU (`1 pt = 12700 EMU`, 16:9 slide = `9144000 x 5143500 EMU` = `720 x 405 pt`).
- **Deterministic object IDs**: Provide deterministic `objectId` values (`5` to `50` chars, starting with `[a-zA-Z0-9_]`) so follow-up style requests target the exact element.

### Rendering, typography, and export

- **PPTX to Google Slides rendering**: Size arrow textboxes (`→`/`↓`) to at least `0.35 in` wide (narrower boxes clip to dashes on import), and inset top accent bars on tall `ROUND_RECTANGLE` shapes (Google Slides scales corner radii proportionally).
- **French NBSP regexes**: Never put `\b` after non-word currency symbols (`$`, `€`), and bind both currency symbols and multi-letter units (`jours`, `mois`, `ans`, `min`) plus `month YYYY` to prevent orphan line wraps.
- **PDF export includes skipped slides**: `drive.files.export` (`application/pdf`) includes skipped slides, so check `slideProperties.isSkipped` ([recipes.md](references/recipes.md)) and drop skipped or unrequested intro pages with `pypdf` before attaching exported decks to Gmail drafts.

## Documentation

- [Google Slides API](https://developers.google.com/workspace/slides/api/guides/presentations)
- [Slides `batchUpdate`](https://developers.google.com/workspace/slides/api/guides/batch)
- [Drive uploads](https://developers.google.com/workspace/drive/api/guides/manage-uploads)
- Companion skills: [write/mockups](../mockups/GUIDE.md) (native editable product UI mockups in Google Slides), [draft](../../../draft/SKILL.md), [write/typst-deck](../typst-deck/GUIDE.md), [humanize](../../../humanize/SKILL.md), [diagrams-as-code](../../../diagrams-as-code/SKILL.md), [gws](../../../gws/SKILL.md).
