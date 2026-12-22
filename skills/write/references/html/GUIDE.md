---
name: html
description: "Create self-contained offline HTML dashboards, clickable UI prototypes, and briefs in Python (htpy, daisyUI 5, Altair), then upload via gws."
---

# Write Self-Contained HTML Artifacts

Build single-file, zero-CDN HTML dashboards, prototypes, and briefs in Python (`htpy`, Tailwind, daisyUI 5, Altair) for local sharing or Drive previews.

Follow [write](../../SKILL.md#moving-from-draft-to-write) and [humanize](../../../humanize/SKILL.md) for prose, [web-frontend](../../../web-frontend/SKILL.md) for UI floors, [charts](../../../diagrams-as-code/references/charts.md) for charts, and [write/mockups](../mockups.md) for co-editable Slides.

## Core Principles

### Authoring and bundling

- **Zero raw HTML boilerplate**: Write components in Python via [page.py](templates/page.py) (`htpy` + daisyUI) and let [build_html.py](scripts/build_html.py) inline CSS.
- **Single-file offline bundle**: Inline all CSS, JS, `data:` URIs, and pre-aggregated data with zero CDNs for Drive preview.

### Brand and data boundaries

- **Brand isolation**: Pass `--theme fmind` for Fmind work, or `--theme neutral` or `--theme <client.css>` for customer work so Fmind tokens never leak.
- **Synthetic data only**: Never embed real or hidden sensitive rows, because Drive viewers can inspect every JSON object in the file.

## Workflow

### 1. Generate fragments in isolated scratch

- Copy [page.py](templates/page.py) into `$SCRATCH` and adapt it to emit `body.html`, optional `head.html` (embed Vega once via `vl_convert.javascript_bundle()`), and optional `app.js`.

```bash
umask 077 && SCRATCH="$(mktemp -d)" && trap 'rm -rf "$SCRATCH"' EXIT
cp ~/.agents/skills/write/references/html/templates/page.py "$SCRATCH/page.py"
uv run --no-project --exclude-newer '2 days' \
  "$SCRATCH/page.py" "$SCRATCH" --theme fmind
```

### 2. Compile CSS and run the offline gate

- Run [build_html.py](scripts/build_html.py) (`python3 -I`, stdlib only) with pinned `tailwindcss` ([tailwind](../../../web-frontend/references/tailwind.md), not globally bundled) to inline Tailwind and SHA-256-verified daisyUI.
- Rejects external/relative assets, duplicate doctypes, and oversized files (`check file.html --json` audits existing HTML).
- Omit `--head-file` when there are no charts.

```bash
python3 -I ~/.agents/skills/write/references/html/scripts/build_html.py bundle \
  "$SCRATCH/body.html" -o "$SCRATCH/artifact.html" \
  --title "<Title>" --theme fmind \
  --scan "$SCRATCH/page.py" --head-file "$SCRATCH/head.html" --script-file "$SCRATCH/app.js" --json
```

### 3. Verify offline in headless Chrome

- Open the bundle in [playwright](../../../web-frontend/references/playwright.md) with external requests aborted.
- In [chrome-devtools](../../../web-frontend/references/chrome-devtools.md), serve `$SCRATCH` on `127.0.0.1` with `--isolated` and `--no-file-navigations`.
- Verify zero console errors and `scrollWidth <= innerWidth` at 1440x900 and 390x844, then inspect captures (`fmind-review-uiux` or `fmind-review-visuals`).

### 4. Upload privately to Google Drive

- After explicit approval, upload via [`drive_upload.py`](../../../gws/scripts/drive_upload.py) (`--dry-run --json` first) omitting `--target-mime` to keep `text/html`.

## Gotchas

### Authoring and Tailwind scanning

- **`htpy` `#` shorthand**: Pass arbitrary classes via `class_="..."` instead of `".bg-[#...]"`, preferring semantic tokens (`bg-primary`, `bg-selection`, `text-muted`).
- **Duplicate doctypes**: `htpy.html` emits `<!doctype html>`, so pass body-only markup to `bundle` or audit full files with `check`.
- **Dynamic class scanning**: Pass `--scan "$SCRATCH/page.py"` (or `--scan app.js`) so Tailwind keeps toggled classes.

### Charts and Drive preview limits

- **Single Vega runtime**: Call `vl_convert.javascript_bundle("window.vegaEmbed = vegaEmbed;")` once in `head.html` and mount via `window.vegaEmbed(selector, spec, { actions: false, renderer: 'svg' })`.
- **No backend posts**: Drive blocks `fetch()` and form posts, so add badges like `[S2: Settings]` and use pre-filled links or clipboard copy.

## Documentation

### External docs

- [htpy docs](https://htpy.dev/)
- [daisyUI standalone CLI](https://daisyui.com/docs/install/standalone/)
- [Tailwind standalone CLI](https://tailwindcss.com/docs/installation/tailwind-cli)
- [Altair docs](https://altair-viz.github.io/)
- [Google Drive HTML preview](https://workspaceupdates.googleblog.com/2026/12/preview-html-files-natively-in-google-drive.html)

### Companion skills

- [write/mockups](../mockups.md)
- [web-frontend](../../../web-frontend/SKILL.md)
- [diagrams-as-code/charts](../../../diagrams-as-code/references/charts.md)
- [gws](../../../gws/SKILL.md)
