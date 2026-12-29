---
name: slides
description: "Create or update native editable Google Slides via gws slides and Drive upload."
---

# Write Google Slides

Build native editable 16:9 Google Slides via [gws](../../../gws/SKILL.md) (`gws slides`) and `dot tool gws drive-upload`.

Follow [write](../../SKILL.md#moving-from-draft-to-write) after an approved [draft](../draft.md), [humanize](../../../humanize/SKILL.md) for voice, [mockups](../mockups.md) for UI screens, and [recipes.md](recipes.md) for payloads.

## Authoring Paths

- **Template copy + `replaceAllText`**: Copy via `gws drive files copy` with `parents: ["<FOLDER_ID>"]` to override ACLs.
- Patch placeholders with `requiredRevisionId` per [recipes.md](recipes.md).
- **Native Slides API**: Create via `presentations.create`, move to `<FOLDER_ID>`, delete the default slide, and apply `batchUpdate` ([recipes.md](recipes.md)).
- **Private local images (`.pptx` -> Slides)**: Build an editable `10 x 5.625 in` `.pptx` and import via `dot tool gws drive-upload` ([recipes.md](recipes.md)).
- Avoid public HTTPS URLs for `createImage`.

## Workflow

1. **Setup**: Use `$SCRATCH` and the `modifiedTime` check from [write](../../SKILL.md#1-isolate-scratch-and-verify-live-drive-state), verifying `gws auth status` and folder or template IDs.
1. **Build or patch**: Dry-run `gws slides presentations batchUpdate --dry-run` first.
   - Keep `presentationId` in `--params` and `writeControl.requiredRevisionId` on existing decks.
1. **Verify visually**: Confirm slide count (`presentations get`), check `isSkipped`, export PDF or thumbnails, and inspect every frame.
   - Run `fmind-review-visuals` plus [humanize](../../../humanize/SKILL.md#align--pre-send-gate).
1. **Hand off**: Return `[<Title>](https://docs.google.com/presentation/d/<ID>/edit)` and never widen Drive sharing without explicit approval.

## Story Deck Arc & Slide Grammar

Use short 2 to 5 word bold titles + 1-line lead, soft-pastel variety, zero prose walls, zero emojis, clickable italic _Source:_, and speaker-note traceability.

| Stage | Role                          | Layout variety                                           |
| :---- | :---------------------------- | :------------------------------------------------------- |
| 1     | **Cover** (`DRAFT` if draft)  | Left accent bar + quiet metadata                         |
| 2     | **Why Now** (no fake metrics) | 2 contrast cards (`Today` vs. `Target`)                  |
| 3     | **Core Concept & Fit**        | 3 to 5 box diagram + bullets, or 2x2 pastel quadrant     |
| 4     | **Verified Proof**            | `[Screenshot: ...]`, structure diagram, or 4-step flow   |
| 5     | **Safeguards & Limits**       | 2-column table (highlighted winner) + honest limits note |
| 6     | **Bounded Pilot & Ask**       | Step tiles + `Decision needed:` + `Risk & safeguard:`    |

- **Honest proof**: Prefer contrast cards, qualitative tables (`Licensing`, `Data boundary`, `Lock-in`), real maturity limits, and 30-day pilots over guessed ROI.
- **Headers and footers**: Use one top-right `DRAFT` pill + `[DRAFT] ` title prefix while drafting (never repeated on metrics).
- Format footers strictly as `Deck Title  |  <Month YYYY>` and `3 / 10`, with zero variant tags or pill kickers.
- **Variety and restraint**: Mix cards, tables, diagrams, charts, and bold-led bullets (introduce bullets under diagrams with a label like **In practice:**).
- Keep nuance in speaker notes and match card height to content.

## Gotchas

- **No public URLs for `createImage`**: Never publish Drive images for `createImage`, importing via `.pptx` and `dot tool gws drive-upload` instead.
- **Template ACLs**: `drive.files.copy` inherits destination `parents` ACLs, so verify with `gws drive permissions list`.
- **EMU and sizing**: `1 pt = 12700 EMU`, 16:9 canvas = `9144000 x 5143500 EMU` (`720 x 405 pt`, `.pptx` `10 x 5.625 in` to avoid `0.75x` downscaling).
- **Deterministic object IDs**: Use `5` to `50` char IDs starting with `[a-zA-Z0-9_]` so style updates target exact elements.
- **PPTX import sizing**: Keep arrow boxes (`→`/`↓`) at least `0.35 in` wide to avoid dash clipping, and inset top accent bars on tall `ROUND_RECTANGLE` shapes.
- **French NBSP regexes**: `€` and `$` are non-word chars (`\W`), so `\b` fails between them and whitespace.
- Use lookbehinds/whitespace like `(?<=[€$])\s+`, binding units (`jours`, `mois`, `ans`, `min`) and `month YYYY` with `\u00A0`.
- **Skipped slides in PDF export**: `drive.files.export` includes skipped slides.
- Check `slideProperties.isSkipped` ([recipes.md](recipes.md)) and drop extras with `pypdf` before attaching.
