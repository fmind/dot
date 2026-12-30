---
name: web-ui
description: "Build server-rendered Go web UIs with GOTH (templ, vendored HTMX, standalone Tailwind, embed.FS)."
---

# Go Web UI (GOTH)

Build server-rendered HTML apps as one static Go binary using `templ`, vendored HTMX, standalone Tailwind, and native HTML with zero Node.js.

## Stack & Layout

- **Templates (`a-h/templ`)**: Pin `"aqua:a-h/templ"` in `mise.toml` and add `github.com/a-h/templ` to `go.mod`.
- **Styling (Tailwind)**: Follow [web-frontend/tailwind](../../web-frontend/references/tailwind.md) for standalone `tailwindcss`, `@source`, and `~/.agents/themes/tailwind/fmind.css`.
- **Vendored HTMX**: Download and commit pinned HTMX under `static/vendor/htmx.min.js`, serving via `//go:embed static` with SHA-256 `?v=<hash>` cache busting.
- **Native HTML before JS**: Prefer `<dialog>`, Popover API, `<details>`, and CSS transitions.
- **Asset layout**: Keep authored CSS in `assets/` and compiled/vendored output in `static/`.
- **Large media**: Serve media-heavy trees via `os.OpenRoot("static")` and `http.ServeContent` instead of `//go:embed`.
- **Templates to copy**:
  - [server.go.template](../templates/web-ui/server.go.template) (`server.go`, exports `NewHandler(logger, version)` directly compatible with [http-api/main.go.template](../templates/http-api/main.go.template))
  - [layout.templ.template](../templates/web-ui/layout.templ.template) (`templates/layout.templ`)
  - [home.templ.template](../templates/web-ui/home.templ.template) (`templates/home.templ`)
  - [styles.css](../templates/web-ui/styles.css) (`assets/styles.css`)

## Security & HTMX Rules

- **CSRF and headers**: Wrap routes with `http.NewCrossOriginProtection()` and `COOP`/`CORP` `same-origin` per [web-frontend](../../web-frontend/SKILL.md).
- **Strict nonce CSP**: Apply per-request CSP nonces via `templ.WithNonce` and `templ.GetNonce`.
- **HTMX strict CSP**: Keep `htmx-config` (`allowEval: false`, `allowScriptTags: false`, `includeIndicatorStyles: false`, `inlineScriptNonce`).
- **CSP template**: Preserve that meta config in [layout.templ.template](../templates/web-ui/layout.templ.template) so HTMX never violates nonce CSP.
- **HTMX fragments**: Prefer `hx-swap="innerHTML"` or `outerHTML` and validate `hx-swap-oob` targets so partial responses stay minimal and predictable.

## Workflow

### 1. Install `templ`, vendor HTMX, format, and generate

```bash
go get github.com/a-h/templ
mkdir -p static/vendor
# download pinned htmx.min.js into static/vendor/htmx.min.js
templ fmt .
templ generate
tailwindcss -i assets/styles.css -o static/app.css --minify
```

### 2. Wire `mise.toml` and test offline

- Add a `generate` task (`templ fmt .`, `templ generate`, `tailwindcss -i assets/styles.css -o static/app.css --minify`) and verify zero dirty diffs in CI.
- Add `*_templ.go` and `static/vendor/` to `.ignore` ([ignore](../templates/ignore)).
- Test full pages, `/health`, HTMX partials, `CrossOriginProtection` `403`, nonce rotation, and `/static/` `Cache-Control` via `httptest.NewRecorder()`.
- Add browser E2E checks via [playwright](../../web-frontend/references/playwright.md) when flows warrant it.
- Pair `tailwindcss --watch` with `templ generate --watch --cmd="go run ./cmd/<slug>"` for local reload.
