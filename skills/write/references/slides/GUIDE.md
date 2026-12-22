---
name: slides
description: "Create or update native editable Google Slides via gws slides and Drive upload."
---

# Write Google Slides

Build and update native editable Google Slides via [gws](../../../gws/SKILL.md) (`gws slides`) and [`drive_upload.py`](../../../gws/scripts/drive_upload.py).

Follow [write](../../SKILL.md#moving-from-draft-to-write) after an approved [draft](../../../draft/SKILL.md), [humanize](../../../humanize/SKILL.md) ([slide examples](../../../humanize/references/examples/slides.md)) for narrative grammar, and [recipes.md](references/recipes.md) for payloads.

## Authoring Paths

- **Template copy + `replaceAllText` (preferred with a brand master)**: Copy via `gws drive files copy` with `parents: ["<FOLDER_ID>"]` (overrides source ACLs), then patch placeholders via `batchUpdate` ([recipes.md](references/recipes.md)).
- **Native Slides API**: Create via `presentations.create`, move to `<FOLDER_ID>`, delete the default slide, apply `batchUpdate` requests, and read back slide count ([recipes.md](references/recipes.md)).
- **Private local images (`python-pptx` -> Slides)**: Build an editable `.pptx` locally and convert via [`drive_upload.py`](../../../gws/scripts/drive_upload.py) (`--target-mime application/vnd.google-apps.presentation`), avoiding public HTTPS URLs for `createImage` ([recipes.md](references/recipes.md)).

```bash
uv run --no-project \
  --exclude-newer '2 days' --with 'python-pptx==<version>' python3 build_deck.py
```

## Workflow

### 1. Isolate scratch and verify auth

- Run from a `077` scratch dir per [gws](../../../gws/SKILL.md#workflow) and [write](../../SKILL.md#moving-from-draft-to-write).
- Verify `gws auth status`, folder or template IDs (`supportsAllDrives: true`), and live `modifiedTime` with `writeControl.requiredRevisionId`.

```bash
umask 077 && SCRATCH="$(mktemp -d)" && trap 'rm -rf "$SCRATCH"' EXIT
```

### 2. Build or patch with dry-run first

- Inspect `gws slides presentations batchUpdate --dry-run` before mutating.
- Keep `presentationId` in `--params`, `requests` in `--json`, and `writeControl.requiredRevisionId` on existing decks.

### 3. Verify visually and read back

- Confirm slide count via `gws slides presentations get`, then export PDF (`drive.files.export`) or fetch thumbnails (`presentations.pages.getThumbnail`).
- Inspect rendered frames visually, then run `fmind-review-visuals` and the [humanize pre-send gate](../../../humanize/SKILL.md#pre-send-gate).

```bash
gws slides presentations get --params '{"presentationId":"<ID>","fields":"presentationId,title,slides(objectId)"}'
```

### 4. Hand off

- Return `[<Title>](https://docs.google.com/presentation/d/<ID>/edit)` and never widen Drive sharing without explicit approval.

## Gotchas

### Privacy and access control

- **No public URLs for `createImage`**: Never publish Drive images for `createImage`, importing via `.pptx` and `drive_upload.py` instead.
- **Template ACLs**: `drive.files.copy` inherits destination `parents` ACLs, so verify with `gws drive permissions list`.

### API geometry and IDs

- **EMU geometry**: Express geometry in EMU (`1 pt = 12700 EMU`, 16:9 canvas = `9144000 x 5143500 EMU` or `720 x 405 pt`).
- **Deterministic object IDs**: Use `5` to `50` char IDs starting with `[a-zA-Z0-9_]` so style updates target exact elements.

### Rendering, typography, and export

- **PPTX import sizing**: Keep arrow boxes (`→`/`↓`) at least `0.35 in` wide to avoid dash clipping, and inset top accent bars on tall `ROUND_RECTANGLE` shapes.
- **French NBSP regexes**: Never place `\b` after currency symbols (`$`, `€`), and bind symbols, units (`jours`, `mois`, `ans`, `min`), and `month YYYY`.
- **Skipped slides in PDF export**: `drive.files.export` includes skipped slides, so check `slideProperties.isSkipped` ([recipes.md](references/recipes.md)) and drop extras with `pypdf` before attaching.

## Documentation

### Official docs

- [Google Slides API](https://developers.google.com/workspace/slides/api/guides/presentations)
- [Slides `batchUpdate`](https://developers.google.com/workspace/slides/api/guides/batch)
- [Drive uploads](https://developers.google.com/workspace/drive/api/guides/manage-uploads)

### Related formats

- [write/mockups](../mockups.md)
- [draft](../../../draft/SKILL.md)

### Prose, visuals, and auth

- [humanize](../../../humanize/SKILL.md)
- [diagrams-as-code](../../../diagrams-as-code/SKILL.md)
- [gws](../../../gws/SKILL.md)
