---
name: web-ui
description: "Build server-rendered Go web UIs with GOTH (templ, vendored HTMX, standalone Tailwind, embed.FS)."
---

# Go Web UI (GOTH)

Build server-rendered HTML apps as one static Go binary using `templ`, vendored HTMX, standalone Tailwind, and native HTML with zero Node.js.

## Stack & layout

- **Templates (`a-h/templ`)**: Pin `"aqua:a-h/templ"` in `mise.toml` and add `github.com/a-h/templ` to `go.mod`.
- **Styling (Tailwind)**: Follow [web-frontend/tailwind](../../web-frontend/references/tailwind.md) for standalone `tailwindcss`, `@source`, and `themes/tailwind/fmind.css` synced via `theme sync`.
- **Vendored HTMX**: Download and commit pinned HTMX under `static/vendor/htmx.min.js`, serving via `//go:embed static` with SHA-256 `?v=<hash>` cache busting.
- **Native HTML before JS**: Prefer `<dialog>`, Popover API, `<details>`, and CSS transitions.
- **Asset layout**: Keep authored CSS in `assets/` and compiled/vendored output in `static/`.
- **Large media**: Serve media-heavy trees via `os.OpenRoot("static")` and `http.ServeContent` instead of `//go:embed`.
- **File layout**: Keep `server.go` (exporting `NewHandler(logger, version)` for `cmd/<slug>/main.go`), `templates/layout.templ` + page `.templ` views, and `assets/styles.css`.

## Security & HTMX rules

- **CSRF and headers**: Wrap routes with `http.NewCrossOriginProtection()` and `COOP`/`CORP` `same-origin` per [web-frontend](../../web-frontend/SKILL.md).
- **Strict nonce CSP**: Apply per-request CSP nonces via `templ.WithNonce` and `templ.GetNonce`.
- **HTMX strict CSP**: Emit `htmx-config` in `templates/layout.templ` so HTMX respects per-request nonces and blocks inline eval.
- **HTMX fragments**: Prefer `hx-swap="innerHTML"` or `outerHTML` and validate `hx-swap-oob` targets so partial responses stay minimal and predictable.

```go
func htmxConfigMeta(nonce string) string {
	return fmt.Sprintf(`{"includeIndicatorStyles":false,"allowEval":false,"allowScriptTags":false,"inlineScriptNonce":%q}`, nonce)
}
// In templates/layout.templ <head>:
// <meta name="htmx-config" content={ htmxConfigMeta(templ.GetNonce(ctx)) }/>
```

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
