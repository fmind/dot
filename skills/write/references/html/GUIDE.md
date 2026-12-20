---
name: html
description: "Create self-contained offline HTML dashboards, clickable UI prototypes, and briefs in Python (htpy, daisyUI 5, Altair), then upload via gws."
---

# Write Self-Contained HTML Artifacts

Build single-file, zero-CDN HTML dashboards, clickable prototypes, and briefs in Python (`htpy`, standalone Tailwind, daisyUI 5, offline Altair) for local sharing or native Google Drive HTML previews.

Follow [write](../../SKILL.md#moving-from-draft-to-write) and [humanize](../../../humanize/SKILL.md) for clarity, [web-frontend](../../../web-frontend/SKILL.md) for UI and a11y floors (or hosted web apps), [diagrams-as-code/charts](../../../diagrams-as-code/references/charts.md) for chart rules, and [write/mockups](../mockups/GUIDE.md) when teammates must co-edit layouts in Slides.

## Core Principles

### Authoring and bundling

- **Zero raw HTML or CSS boilerplate**: Author components in typed Python via [page.py](templates/page.py) (`htpy` + daisyUI classes) and let [build_html.py](scripts/build_html.py) compile minimal inline CSS and wrap the document.
- **Strict single-file offline bundle**: Google Drive's isolated preview blocks external URLs and relative paths, so inline all CSS, JS, images (`data:` URIs), and pre-aggregated data inside one `.html` file with zero runtime CDNs.

### Brand and data boundaries

- **Brand isolation**: Pass `--theme fmind` (default, `~/.agents/themes/{tailwind,daisyui}/fmind.css`) for Fmind work, and `--theme neutral` or `--theme <client.css>` for customer work so Fmind tokens never leak.
- **Zero real or hidden sensitive data**: Use synthetic data in prototypes, since anyone with Drive access can inspect every embedded JSON row regardless of UI filters.

## Workflow

### 1. Generate fragments in isolated scratch

- Adapt [page.py](templates/page.py) to emit `body.html`, optional `head.html` (embed Vega once via `vl_convert.javascript_bundle()` only when charts exist), and optional `app.js` (pass `--theme neutral` for customer charts).

```bash
umask 077 && SCRATCH="$(mktemp -d)" && trap 'rm -rf "$SCRATCH"' EXIT
UV_MALWARE_CHECK=1 uv run --preview-features malware-check --no-project --exclude-newer '2 days' \
  page.py "$SCRATCH" --theme fmind
```

### 2. Compile CSS and run the fail-closed offline gate

- Run [build_html.py](scripts/build_html.py) (`python3 -I`, stdlib only) from a project or mise context with pinned `tailwindcss` ([tailwind](../../../web-frontend/references/tailwind.md); not globally bundled) to inline Tailwind `4.3.5` plus SHA-256-verified daisyUI `5.8.3` and reject external or relative assets, duplicate doctypes, or oversized files.
- Omit `--head-file` when there are no charts, and use `build_html.py check file.html --json` to audit an existing `.html` file.

```bash
python3 -I ~/.agents/skills/write/references/html/scripts/build_html.py bundle \
  "$SCRATCH/body.html" -o "$SCRATCH/artifact.html" \
  --title "<Title>" --theme fmind \
  --scan page.py --head-file "$SCRATCH/head.html" --script-file "$SCRATCH/app.js" --json
```

### 3. Verify offline in headless Chrome

- With [playwright](../../../web-frontend/references/playwright.md), open the bundled `.html` with all external requests aborted.
- With [chrome-devtools](../../../web-frontend/references/chrome-devtools.md) (`agent-chrome` blocks `file://`), serve `$SCRATCH` over loopback `127.0.0.1` and start `agent-chrome start --isolated --workspace "$SCRATCH" --allow "http://127.0.0.1:*"` (use `xdg-open` on Linux VMs for quick local preview).
- Confirm zero console or page errors and `scrollWidth <= innerWidth` at `1440x900` and `390x844`, then inspect captures (`fmind-review-uiux` or `fmind-review-visuals` on stakeholder deliverables).

### 4. Upload privately to Google Drive

- After explicit approval, follow [gws](../../../gws/SKILL.md) with [`drive_upload.py`](../../../gws/scripts/drive_upload.py) (`--dry-run --json` first) and omit `--target-mime` so Drive preserves `text/html`.

## Gotchas

### Authoring and Tailwind scanning

- **`htpy` shorthand parses `#` as an element ID**: Pass arbitrary classes via `class_="..."` instead of positional `".bg-[#...]"` strings, and prefer semantic tokens (`bg-primary`, `bg-selection`, `text-muted`).
- **Avoid duplicate `<!doctype html>`**: `htpy.html` emits `<!doctype html>` automatically, so pass only body markup to `build_html.py bundle`, or verify full files with `build_html.py check`.
- **Keep `page.py` scanned**: Pass `--scan page.py` (or `--scan app.js`) so Tailwind compiles dynamically toggled classes.

### Charts and Drive preview limits

- **Deduplicate chart runtimes**: Call `vl_convert.javascript_bundle()` once in `head.html` and mount each chart via `window.vegaEmbed(selector, spec, { actions: false, renderer: 'svg' })` instead of per-chart `chart.to_html(inline=True)`.
- **No backend form saves in Drive preview**: Drive blocks external `fetch()` and form posts, so add visible screen badges like `[S2: Settings]` for native Drive comments and test pre-filled Form links or clipboard copy on your tenant.

## Documentation

- [htpy docs](https://htpy.dev/)
- [daisyUI standalone CLI](https://daisyui.com/docs/install/standalone/)
- [Tailwind standalone CLI](https://tailwindcss.com/docs/installation/tailwind-cli)
- [Altair docs](https://altair-viz.github.io/)
- [Google Drive HTML preview announcement](https://workspaceupdates.googleblog.com/2026/12/preview-html-files-natively-in-google-drive.html)
- Companion skills: [write/mockups](../mockups/GUIDE.md), [web-frontend](../../../web-frontend/SKILL.md), [diagrams-as-code/charts](../../../diagrams-as-code/references/charts.md), [gws](../../../gws/SKILL.md).
