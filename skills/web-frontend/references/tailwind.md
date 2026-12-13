---
name: tailwind
description: "Compile standalone Tailwind CSS in Python web apps via mise without Node."
---

# Standalone Tailwind for Python Web Applications

Compile Tailwind via the standalone `tailwindcss` binary in `mise.toml` without adding a Node dependency graph. [web-frontend](../SKILL.md) owns CSS authoring, and FastAPI, Django, or Litestar owns static serving.

## Workflow

### 1. Pin standalone `tailwindcss` in `mise.toml`

- Pin per project (not installed globally, picking glibc on Linux since musl needs `/lib/ld-musl-*`).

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

- Map `assets/styles.css` -> `src/<package>/static/css/app.css` so wheels and runtime containers bundle compiled assets without extra root copies.
- Vendor static JS locally (such as version-pinned `htmx.min.js` with SHA-256 verification into `static/vendor/`, never runtime CDNs), exclude generated CSS from formatters, and gitignore compiled outputs only if `build` always regenerates them.
- Write complete class literals (`text-red-600`, never `text-{{ color }}-600`), reserve `@source inline(...)` for bounded dynamic sets, and normalize arbitrary utilities with `tailwindcss canonicalize --css assets/styles.css <classes>`.

```css
/* Docs: https://tailwindcss.com/docs/detecting-classes-in-source-files */
@import "tailwindcss" source(none);
@source "../src/<package>/templates";
@source "../src/<package>";
```

### 3. Wire build, watch, and backend serving

- Run `build:css` inside `mise.toml` `build` before `uv build` or Docker COPY, using `--watch=always` only under a closed-stdin supervisor and stopping task-owned watchers when done.
- Mount compiled files via [fastapi](../../python/references/fastapi/GUIDE.md) (`StaticFiles` plus `Jinja2Templates`), [litestar](../../python/references/litestar/GUIDE.md) (`create_static_files_router`), or [django](../../python/references/django/GUIDE.md) (`STATICFILES_DIRS` plus `{% static %}`). Set `Cache-Control: public, max-age=31536000, immutable` only on content-hashed filenames, using short revalidated caching on unhashed `app.css`.
- Verify clean `--minify` output includes classes from nested templates, conditionals, and Python strings (and drops a removed fixture class), then inspect styles and responsive or keyboard states via [chrome-devtools](chrome-devtools.md).

```toml
# Docs: https://mise.jdx.dev/tasks/
[tasks."build:css"]
run = "tailwindcss -i assets/styles.css -o src/<package>/static/css/app.css --minify"

[tasks."watch:css"]
run = "tailwindcss -i assets/styles.css -o src/<package>/static/css/app.css --watch"
```

## Gotchas

- **Explicit roots prevent cwd drift**: `source(none)` plus `@source` keeps root and CI invocations identical. Register gitignored or external template paths explicitly because Tailwind scans raw text rather than Python or Jinja ASTs.
- **Apply brand tokens**: For Fmind apps, copy `~/.agents/themes/tailwind/fmind.css` into project `assets/fmind.css` and `@import "./fmind.css";` after `tailwindcss` (never import a `~/` path in CSS). Copy `daisyui/fmind.css` after the plugin with `themes: false`, and follow [diagrams-as-code](../../diagrams-as-code/SKILL.md) for published visual assets.
- **HTMX strict-CSP and swap sync**: When pairing vendored `htmx.min.js` (`2.0.x`) with nonce-only `script-src` and `style-src 'self'` (no `unsafe-inline` or `unsafe-eval`), set `<meta name="htmx-config" content='{"allowEval":false,"allowScriptTags":false,"includeIndicatorStyles":false,"inlineScriptNonce":"<nonce>"}'>` (add `"inlineStyleNonce"` only if `style-src` also carries a nonce), define `.htmx-indicator` in CSS, avoid `hx-on:` and `js:` attributes, and sync out-of-target filter forms on reset via `hx-swap-oob` so later `hx-include` swaps never send stale inputs.

## Documentation

- [Standalone CLI](https://tailwindcss.com/docs/installation/tailwind-cli)
- [Source detection](https://tailwindcss.com/docs/detecting-classes-in-source-files)
- [Tailwind CSS releases](https://github.com/tailwindlabs/tailwindcss/releases)
