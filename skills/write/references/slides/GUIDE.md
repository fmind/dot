---
name: slides
description: "Create or update native editable Google Slides via gws slides and Drive upload."
---

# Write Google Slides

Native editable Google Slides plumbing via [gws](../../../gws/SKILL.md) (`gws slides`) and [`drive_upload.py`](../../../gws/scripts/drive_upload.py). Follow [write](../../SKILL.md#moving-from-draft-to-write) when moving from an approved [draft](../../../draft/SKILL.md), [humanize](../../../humanize/SKILL.md) ([slide examples](../../../humanize/references/examples/slides.md)) for narrative and soft-pastel slide grammar, and [recipes.md](references/recipes.md) for `batchUpdate` and `python-pptx` snippets. For pixel-perfect Typst PDF/Retina decks, use [write/typst-deck](../typst-deck/GUIDE.md).

## Authoring Paths

1. **Client template copy + `replaceAllText` (preferred when a brand master exists)**: copy via `gws drive files copy` with explicit `parents: ["<FOLDER_ID>"]` (overrides source ACLs), then patch placeholders via `gws slides presentations batchUpdate` ([recipes.md](references/recipes.md)).
1. **Native Slides API (`presentations.create` + `batchUpdate`)**: create a deck (`gws slides presentations create`), move it to `<FOLDER_ID>`, delete the default slide, apply `batchUpdate` requests (`createSlide`, `createShape`, `insertText`, `updateTextStyle`), and read back slide count ([recipes.md](references/recipes.md)).
1. **Private local images (`python-pptx` -> Slides)**: `gws slides` `createImage` needs a public HTTPS URL. Never publish private figures. Build an editable `.pptx` with `uv run --with python-pptx` and convert privately via [`drive_upload.py`](../../../gws/scripts/drive_upload.py) (`--target-mime application/vnd.google-apps.presentation`, [recipes.md](references/recipes.md)).

## Workflow

1. **Isolate scratch and verify auth**: follow [gws](../../../gws/SKILL.md#workflow) and [write](../../SKILL.md#moving-from-draft-to-write) (`umask 077; SCRATCH="$(mktemp -d)"`, `gws auth status`, folder/template IDs with `supportsAllDrives: true`, and live `modifiedTime` paired with `writeControl.requiredRevisionId` on `batchUpdate`).
1. **Build or patch (dry-run first)**: inspect `gws slides presentations batchUpdate --dry-run` before mutating. Keep `presentationId` in `--params` and `requests` in `--json` (set `writeControl.requiredRevisionId` when editing an existing deck).
1. **Verify visually and read back**: confirm slide count via `gws slides presentations get --params '{"presentationId":"<ID>","fields":"presentationId,title,slides(objectId)"}'`, export a PDF preview via `gws drive files export` (`mimeType: application/pdf`) or fetch slide thumbnails (`presentations.pages.getThumbnail`), inspect rendered frames visually, and run `fmind-review-visuals` plus the [humanize pre-send gate](../../../humanize/SKILL.md#pre-send-gate).
1. **Hand off**: return `[<Title>](https://docs.google.com/presentation/d/<ID>/edit)` and never widen Drive sharing without explicit approval.

## Gotchas

- **No public URLs for `createImage`**: never make Drive images public just to call `createImage`. Import via `.pptx` + `drive_upload.py` instead.
- **Units and IDs**: Slides API geometry uses EMU (`1 pt = 12700 EMU`, and a 16:9 slide is `9144000 x 5143500 EMU` = `720 x 405 pt`). Provide deterministic `objectId` values (`5` to `50` chars, starting with `[a-zA-Z0-9_]`) so follow-up style requests target the exact element.
- **Template ACLs**: `drive.files.copy` inherits destination `parents` ACLs. Verify them with `gws drive permissions list`.
- **PPTX to Google Slides rendering and French NBSP**: size arrow textboxes (`→`/`↓`) to at least `0.35 in` wide (narrower boxes clip to dashes on import), inset top accent bars on tall `ROUND_RECTANGLE` shapes (Google Slides scales corner radii proportionally), and never put `\b` after non-word currency symbols (`$`, `€`) in French NBSP regexes. Bind both currency symbols and multi-letter units (`jours`, `mois`, `ans`, `min`) plus `month YYYY` to prevent orphan line wraps.
- **PDF export includes skipped slides**: `drive.files.export` (`application/pdf`) includes skipped slides. Check `slideProperties.isSkipped` ([recipes.md](references/recipes.md)) and drop skipped or unrequested intro pages with `pypdf` before attaching exported decks to Gmail drafts.

## Documentation

- [Google Slides API](https://developers.google.com/workspace/slides/api/guides/presentations), [Slides `batchUpdate`](https://developers.google.com/workspace/slides/api/guides/batch), [Drive uploads](https://developers.google.com/workspace/drive/api/guides/manage-uploads)
- Companions: [design](../../../design/SKILL.md) (native editable product UI mockups in Google Slides), [draft](../../../draft/SKILL.md), [write/typst-deck](../typst-deck/GUIDE.md), [humanize](../../../humanize/SKILL.md), [diagrams-as-code](../../../diagrams-as-code/SKILL.md), [gws](../../../gws/SKILL.md).
