---
name: tailwind
description: "Compile standalone Tailwind CSS in Go GOTH and Python web apps via mise without Node."
---

# Standalone Tailwind for Go & Python Web Apps

Compile Tailwind via the standalone `tailwindcss` binary ([CLI docs](https://tailwindcss.com/docs/installation/tailwind-cli)) in `mise.toml` without a Node dependency graph.

[go/web-ui](../../go/references/web-ui.md) owns `templ` + HTMX + `embed.FS` serving and [python/fastapi](../../python/references/fastapi.md) owns Python static serving.

## Workflow

### 1. Pin standalone `tailwindcss` in `mise.toml`

- Pin `github:tailwindlabs/tailwindcss` per project rather than globally, picking glibc on Linux because musl needs `/lib/ld-musl-*`.

```toml
# Docs: https://mise.jdx.dev/dev-tools/backends/github.html
[tools."github:tailwindlabs/tailwindcss"]
version = "latest"

[tools."github:tailwindlabs/tailwindcss".platforms]
linux-arm64 = { asset_pattern = "tailwindcss-linux-arm64" }
linux-x64 = { asset_pattern = "tailwindcss-linux-x64" }
macos-arm64 = { asset_pattern = "tailwindcss-macos-arm64" }
```

### 2. Pick one input, output, and explicit `@source` roots

- Map `assets/styles.css` to `static/app.css` in Go GOTH apps, or `src/<package>/static/css/app.css` in Python apps.
- Exclude generated CSS from formatters, and reserve `@source inline(...)` for bounded dynamic class sets scanners cannot see statically.

```css
/* Docs: https://tailwindcss.com/docs/detecting-classes-in-source-files */
@import "tailwindcss" source(none);
@source "../templates";
```

### 3. Wire build, watch, and brand tokens

- Run `build:css` inside `mise.toml` `build` before `go build`, `uv build`, or Docker `COPY`, using `--watch=always` only under a closed-stdin supervisor.
- Set `Cache-Control: public, max-age=31536000, immutable` only on content-hashed filenames, using short revalidated caching on unhashed `app.css`.
- For personal Fmind styling, sync `themes/tailwind/fmind.css` to `assets/fmind.css` via `theme sync --file themes/tailwind/fmind.css=assets/fmind.css` and gate with `theme check`.
- Add `@import "./fmind.css";` after `tailwindcss`, and never import `~/` in CSS.

```toml
[tasks."build:css"]
run = "tailwindcss -i assets/styles.css -o static/app.css --minify"

[tasks."watch:css"]
run = "tailwindcss -i assets/styles.css -o static/app.css --watch"
```

## Gotchas

- **Explicit roots**: `source(none)` plus `@source` prevents cwd drift across root and CI runs and avoids scanning `go.sum` or `vendor/`.
- **Extra template dirs**: Register additional template dirs (`../internal/templates`) explicitly.
- **Verify minified classes**: Inspect rendered output via [chrome-devtools](chrome-devtools.md) to verify nested `.templ` or Jinja classes survive `--minify`.
