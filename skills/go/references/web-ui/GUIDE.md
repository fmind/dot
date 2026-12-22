---
name: web-ui
description: "Build server-rendered Go web UIs with stripped-down GOTH (templ, vendored HTMX, Tailwind v4, embed.FS, zero custom JS)."
---

# Go Web UI (GOTH)

Build interactive server-rendered HTML apps as one static Go binary using templ, vendored HTMX, standalone Tailwind CSS v4, and native HTML with zero Node.js, esbuild, or custom JavaScript.

## Defaults

### Stripped-down GOTH stack

- **Templates (`a-h/templ`)**: Pin `templ` with `go get -tool` and use it for type-safe Go HTML generation and formatting.
- **Hypermedia (HTMX vendored)**: Commit pinned HTMX under `static/vendor/htmx.min.js` and serve via `//go:embed static` with SHA-256 `?v=<hash>` immutable cache busting.
- **Styling (Tailwind CSS v4 standalone)**: Pin `github:tailwindlabs/tailwindcss` in project `mise.toml` (no Node) and compile `assets/styles.css` into `static/app.css`.
- **Native HTML before JS**: Prefer `<dialog>`, Popover API, `<details>`, and CSS transitions, vendoring Alpine.js only when one screen needs isolated client state.

### Opt-in additions

- **i18n and E2E**: Add `golang.org/x/text` for multi-language sites and Playwright for full browser E2E checks when flows warrant it.
- **Real-time dashboards (Datastar v1)**: Use `starfederation/datastar-go` plus Datastar v1 (~12 KB) to replace HTMX and Alpine on SSE-heavy live views.

### Layout and safety

- **Templates**: Copy [layout.templ.template](templates/layout.templ.template), [home.templ.template](templates/home.templ.template), [styles.css](templates/styles.css), [server.go.template](templates/server.go.template), [server_test.go.template](templates/server_test.go.template), and [air.toml](templates/air.toml).
- **Ignore rules**: Add `*_templ.go` and `static/vendor/` to `.ignore`.
- **Git attributes**: Add `*.templ text eol=lf` and binary rules for `*.png`, `*.jpg`, and `*.webp` to `.gitattributes`.
- **Asset separation**: Keep authored CSS in `assets/` and only compiled or vendored output in `static/` because `//go:embed static` ships the whole directory.
- **CSRF and CSP**: Wrap state-changing routes with `net/http.CrossOriginProtection`, set `includeIndicatorStyles: false` in `htmx-config`, and send strict CSP headers (`default-src 'self'`, `style-src 'self'`, `script-src 'self'`).

## Workflow

### 1. Pin `templ`, generate, and build styles

```bash
go get github.com/a-h/templ@<version>
go get -tool github.com/a-h/templ/cmd/templ@<version>
go tool templ generate
go tool templ fmt .
# compile Tailwind CSS v4 standalone once pinned in mise.toml:
tailwindcss -i assets/styles.css -o static/app.css --minify
```

### 2. Test rendered HTML and HTMX fragments offline

- Assert full-page renders (`GET /`), partial HTMX responses (`GET /partials/greeting`), `CrossOriginProtection` `403` refusals, and embedded `/static/` cache headers using `httptest.NewRecorder()`.
- Run `air` locally for automatic `templ generate` and rebuilds ([air.toml](templates/air.toml)).

## Documentation

- [templ](https://templ.guide/)
- [HTMX](https://htmx.org/)
- [Tailwind CSS](https://tailwindcss.com/docs/installation/tailwind-cli)
- [Datastar](https://data-star.dev/)
- [http-api](../http-api/GUIDE.md)
- [security-and-auth](../security-and-auth.md)
- [cli](../cli/GUIDE.md)
