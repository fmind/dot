---
name: slides
description: "Create or update native editable Google Slides via gws slides and Drive upload."
---

# Write Google Slides

Native editable Google Slides plumbing via [gws](../../../gws/SKILL.md) (`gws slides`) and [`drive_upload.py`](../../../gws/scripts/drive_upload.py). For substantial decks whose narrative is not yet locked, create a near-final `DRAFT`-stamped deck first with [draft](../../../draft/SKILL.md), then verify claims/sources, capture real screenshots/demos, and drop `DRAFT` markers here without expanding approved copy. For pixel-perfect Typst PDF/Retina decks, use [write/typst-deck](../typst-deck/GUIDE.md). Delegate narrative, visual restraint, and brand tokens to [humanize](../../../humanize/SKILL.md), customer brand or `~/.agents/DESIGN.md`, and [diagrams-as-code](../../../diagrams-as-code/SKILL.md).

## Authoring Paths

1. **Client template copy + `replaceAllText` (preferred when a brand master exists)**: copy the template via `gws drive files copy` with explicit `parents: ["<FOLDER_ID>"]` (overrides source ACLs), then patch placeholders via `gws slides presentations batchUpdate`.
1. **Native Slides API (`presentations.create` + `batchUpdate`)**: adapt the starter [draft_slides.py](templates/draft_slides.py) to create a presentation, move to `--drive-folder`, remove the empty default slide, apply `batchUpdate` requests (`createSlide`, `createShape`, `insertText`, `updateTextStyle`), and read back slide count.
1. **Private local images and custom visual decks (`python-pptx` -> Slides)**: `gws slides` `createImage` requires a public HTTPS URL; never publish private figures. Build an editable `.pptx` with `uv run --with python-pptx` embedding local PNGs and native shapes, then convert privately via [`drive_upload.py`](../../../gws/scripts/drive_upload.py) (`--target-mime application/vnd.google-apps.presentation`).

## Slide Grammar (Soft-Pastel Editorial)

Follow [humanize deck outlines](../../../humanize/references/outlines.md#decks-4-to-10-slides-scaled-to-evidence) instead of bare `TITLE_AND_BODY` bullet dumps:

- **Short title, 1-line lead, and layout variety**: clean `DESIGN.md` top blue accent band, short bold blue title (1 to 3 words or crisp headline, plus a 1-line emphasis lead; avoid floating pill kickers), generous whitespace, and varied layouts across slides (centered borderless pastel cards, 1-sentence bullet slides, soft tonal option table, simple flow diagram, full-width readable chart, tonal step tiles, and a prominent orange/red risk and safeguard box below the decision ask). Keep zero prose paragraphs (`~35` to `75` words live, `~50` to `95` words async).
- **Clean footers, sources above footer, and speaker-note traceability**: stamp a clean top-right `DRAFT` pill on every draft slide (including Slide 1) and `[DRAFT]` on unverified draft charts; remove them once verified in `/write`. Keep footers minimal (`Title | Month Year` and `3 / 10`, never variant tags or middots), place italic clickable _Source:_ links cleanly above the footer, and store safe public context and source URLs in **Speaker Notes** (never private data) so humans and agents can trace every claim.

## Workflow

1. **Isolate scratch and verify auth**: run `umask 077; SCRATCH="$(mktemp -d)"` and execute `gws` from `"$SCRATCH"`. Check `gws auth status` without printing secrets and confirm folder/template IDs (`supportsAllDrives: true`).
1. **Build or patch (dry-run first)**: adapt [draft_slides.py](templates/draft_slides.py) or inspect `gws slides presentations batchUpdate --dry-run` before mutating. Keep `presentationId` in `--params` and `requests` in `--json` (set `writeControl.requiredRevisionId` when editing an existing deck).
1. **Verify visually and read back**: confirm slide count via `gws slides presentations get --params '{"presentationId":"<ID>","fields":"presentationId,title,slides(objectId)"}'`, export a PDF preview via `gws drive files export` (`mimeType: application/pdf`) or fetch slide thumbnails (`presentations.pages.getThumbnail`), inspect rendered frames visually, and run `fmind-review-visuals` plus the [humanize pre-send gate](../../../humanize/SKILL.md#pre-send-gate).
1. **Hand off**: return `[<Title>](https://docs.google.com/presentation/d/<ID>/edit)` and never widen Drive sharing without explicit approval.

## Gotchas

- **No public URLs for `createImage`**: never make Drive images public just to call `createImage`; import via `.pptx` + `drive_upload.py` instead.
- **Units and IDs**: Slides API geometry uses EMU (`1 pt = 12700 EMU`; 16:9 slide is `9144000 x 5143500 EMU` = `720 x 405 pt`). Provide deterministic `objectId` values (5 to 50 chars `[a-zA-Z0-9_-]`) so follow-up style requests target the exact element.
- **Template ACLs**: `drive.files.copy` inherits destination `parents` ACLs; verify with `gws drive permissions list`.
- **PPTX to Google Slides rendering and French NBSP**: size arrow textboxes (`→`/`↓`) to at least `0.35 in` wide (narrower boxes clip to dashes on import), inset top accent bars on tall `ROUND_RECTANGLE` shapes (Google Slides scales corner radii proportionally), and never put `\b` after non-word currency symbols (`$`, `€`) in French NBSP regexes; bind both currency symbols and multi-letter units (`jours`, `mois`, `ans`, `min`) plus `month YYYY` to prevent orphan line wraps.

## Documentation

- [Google Slides API](https://developers.google.com/workspace/slides/api/guides/presentations), [Slides `batchUpdate`](https://developers.google.com/workspace/slides/api/guides/batch), [Drive uploads](https://developers.google.com/workspace/drive/api/guides/manage-uploads)
- Companions: [draft](../../../draft/SKILL.md), [write/typst-deck](../typst-deck/GUIDE.md), [humanize](../../../humanize/SKILL.md), [diagrams-as-code](../../../diagrams-as-code/SKILL.md), [gws](../../../gws/SKILL.md).
