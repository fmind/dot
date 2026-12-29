---
name: html
description: "Create self-contained offline HTML dashboards, clickable UI prototypes, and briefs in Python (htpy, daisyUI 5, Altair), then upload via gws."
---

# Write Self-Contained HTML Artifacts

Build single-file, zero-CDN HTML dashboards, prototypes, and briefs in Python (`htpy`, Tailwind, daisyUI 5, Altair) for local sharing or [Google Drive HTML preview](https://workspaceupdates.googleblog.com/2026/12/preview-html-files-natively-in-google-drive.html).

Follow [write](../../SKILL.md#moving-from-draft-to-write) and [humanize](../../../humanize/SKILL.md) for prose, [web-frontend](../../../web-frontend/SKILL.md) for UI floors, [charts](../../../diagrams-as-code/references/charts.md) for charts, and [write/mockups](../mockups.md) for co-editable Slides.

## Core Principles

- **Zero raw HTML boilerplate**: Write components in Python via [page.py](templates/page.py) (`htpy` + daisyUI) so `page.py` compiles Tailwind and inlines assets.
- **Single-file offline bundle**: Inline all CSS, JS, `data:` URIs, and pre-aggregated data with zero CDNs for Drive preview.
- **Brand isolation**: Pass `--theme fmind` for Fmind work, or `--theme neutral` or `--theme <client.css>` for customer work so Fmind tokens never leak.
- **Synthetic data only**: Never embed real or hidden sensitive rows, because Drive viewers can inspect every JSON object in the file.

## Workflow

### 1. Generate and bundle in isolated scratch

- Use `$SCRATCH` from [write](../../SKILL.md#1-isolate-scratch-and-verify-live-drive-state), copy [page.py](templates/page.py), and adapt it to emit one HTML file.
- Ensure `tailwindcss-extra` is on `PATH` (or plain `tailwindcss` plus `--daisyui-dir`) per [tailwind](../../../web-frontend/references/tailwind.md).
- `--theme fmind` requires `~/.agents/themes/{tailwind,daisyui}/fmind.css`, while `--theme neutral` and custom CSS files stay standalone.
- Pass `--scan` for extra template/JS class scanning and `--max-bytes` (default `5_000_000`) to cap bundle size.

```bash
cp ~/.agents/skills/write/references/html/templates/page.py "$SCRATCH/page.py"
UV_MALWARE_CHECK=1 uv run --no-project --preview-features malware-check --exclude-newer '2 days' \
  "$SCRATCH/page.py" -o "$SCRATCH/artifact.html" --title "<Title>" --theme fmind
```

### 2. Verify offline in headless Chrome

- Open in [playwright](../../../web-frontend/references/playwright.md) with `page.route("**/*", lambda r: r.abort())` for non-`file://`/non-`data:` requests.
- Fail if any external request fires, file size `>= 5 MB`, console errors occur, or `scrollWidth > innerWidth` at `1440x900` or `390x844`.
- Inspect captures (`fmind-review-uiux` or `fmind-review-visuals`).
- In [chrome-devtools](../../../web-frontend/references/chrome-devtools.md), serve `$SCRATCH` on `127.0.0.1` with `--isolated` and `--no-file-navigations`.

### 3. Upload privately to Google Drive

- After explicit approval, upload via `dot tool gws drive-upload` (`--dry-run --json` first) omitting `--target-mime` to keep `text/html`.

## Gotchas

- **`htpy` `#` shorthand**: Pass arbitrary classes via `class_="..."` instead of `".bg-[#...]"`, preferring semantic tokens (`bg-primary`, `bg-selection`, `text-muted`).
- **Duplicate doctypes**: `htpy.html` emits `<!doctype html>`, so keep `build_body()` returning body-only elements inside [page.py](templates/page.py).
- **Dynamic class scanning**: `page.py` scans itself automatically. Pass `--scan "$SCRATCH/app.js"` only for extra templates or JS files holding toggled classes.
- **Single Vega runtime**: Call `vl_convert.javascript_bundle("window.vegaEmbed = vegaEmbed;")` once inline in `<head>`.
- Mount charts via `window.vegaEmbed(selector, spec, { actions: false, renderer: 'svg' })`.
- **No backend posts**: Drive blocks `fetch()` and form posts, so add badges like `[S2: Settings]` and use pre-filled links or clipboard copy.
