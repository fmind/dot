---
name: tailwind
description: "Compile standalone Tailwind CSS in Python and Go GOTH web apps via mise without Node."
---

# Standalone Tailwind for Python & Go Web Applications

Compile Tailwind via the standalone `tailwindcss` binary ([CLI docs](https://tailwindcss.com/docs/installation/tailwind-cli)) in `mise.toml` without a Node dependency graph.

[go/web-ui](../../go/references/web-ui/GUIDE.md) and [python/fastapi](../../python/references/fastapi/GUIDE.md) own static serving.

## Workflow

### 1. Pin standalone `tailwindcss` in `mise.toml`

- Pin `github:tailwindlabs/tailwindcss` per project rather than globally, picking glibc on Linux because musl needs `/lib/ld-musl-*`.
- Switch to `github:dobicinaitis/tailwind-cli-extra` (`tailwindcss-extra`) when plugins such as DaisyUI or Typography are needed without Node.

```toml
# Docs: https://mise.jdx.dev/dev-tools/backends/github.html
[tools."github:tailwindlabs/tailwindcss"]
version = "<exact>"

[tools."github:tailwindlabs/tailwindcss".platforms]
linux-arm64 = { asset_pattern = "tailwindcss-linux-arm64" }
linux-x64 = { asset_pattern = "tailwindcss-linux-x64" }
macos-arm64 = { asset_pattern = "tailwindcss-macos-arm64" }
```

### 2. Pick one input, output, and explicit `@source` roots

- Map `assets/styles.css` to `static/app.css` (or `static/dist/styles.css`) in Go GOTH apps, or `src/<package>/static/css/app.css` in Python apps.
- Vendor static JS (`htmx.min.js` with SHA-256 into `static/vendor/`), exclude generated CSS from formatters, and gitignore outputs only when `build` regenerates them.
- Reserve `@source inline(...)` for bounded dynamic class sets that scanners cannot see statically.

```bash
tailwindcss canonicalize --css assets/styles.css <classes>
```

```css
/* Docs: https://tailwindcss.com/docs/detecting-classes-in-source-files */
@import "tailwindcss" source(none);
@source "../internal/templates";
@source "../templates";
```

### 3. Wire build, watch, and backend serving

- Run `build:css` inside `mise.toml` `build` before `go build`, `uv build`, or Docker COPY, using `--watch=always` only under a closed-stdin supervisor.
- Set `Cache-Control: public, max-age=31536000, immutable` only on content-hashed filenames, using short revalidated caching on unhashed `app.css`.
- Verify `--minify` output includes classes from nested `.templ` or Jinja templates, conditionals, and backend strings, then inspect states via [chrome-devtools](chrome-devtools.md).

```toml
[tasks."build:css"]
run = "tailwindcss -i assets/styles.css -o static/app.css --minify"

[tasks."watch:css"]
run = "tailwindcss -i assets/styles.css -o static/app.css --watch"
```

## Gotchas

- **Explicit roots**: `source(none)` plus `@source` prevents cwd drift across root and CI runs. Register gitignored or external template paths explicitly.
- **Brand tokens**: Copy `~/.agents/themes/tailwind/fmind.css` to `assets/fmind.css` and `@import "./fmind.css";` after `tailwindcss` (never import `~/` in CSS).
- **Apply daisyUI tokens**: Copy `~/.agents/themes/daisyui/fmind.css` after the plugin with `themes: false`.
- **HTMX strict-CSP**: With vendored `htmx.min.js` (2.0.x) and nonce-only `script-src`, define `.htmx-indicator` in CSS and avoid `hx-on:` and `js:` attributes.
- **HTMX swap sync**: Sync out-of-target filter forms on reset via `hx-swap-oob` so later `hx-include` swaps never send stale inputs.

```html
<!-- Add "inlineStyleNonce" only if style-src also carries a nonce -->
<meta name="htmx-config" content='{"allowEval":false,"allowScriptTags":false,"includeIndicatorStyles":false,"inlineScriptNonce":"<nonce>"}'>
```
