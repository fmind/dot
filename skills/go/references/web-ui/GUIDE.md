---
name: web-ui
description: "Build server-rendered Go web UIs with stripped-down GOTH (templ, vendored HTMX, Tailwind v4, embed.FS, zero custom JS)."
---

# Go Web UI (GOTH)

Build interactive server-rendered HTML applications as one static Go binary using `templ`, vendored HTMX, standalone Tailwind CSS v4, and native HTML (`<dialog>`, Popover API, `<details>`) with zero Node.js, zero `esbuild`, and zero custom JavaScript.

## Defaults

### Stripped-down GOTH stack

- **Templates (`a-h/templ`)**: Pin `go get -tool github.com/a-h/templ/cmd/templ`, generate type-safe Go components with `go tool templ generate`, and format with `go tool templ fmt .`.
- **Hypermedia (HTMX vendored)**: Commit the pinned HTMX script under `static/vendor/htmx.min.js` and serve it from `//go:embed static` with SHA-256 `?v=<hash>` cache busting (`immutable` cache header).
- **Styling (Tailwind CSS v4 standalone)**: Pin `github:tailwindlabs/tailwindcss` in project `mise.toml` (no Node) and compile `assets/styles.css` into `static/app.css`.
- **i18n and E2E (opt-in)**: Add `golang.org/x/text` for multi-language sites and Playwright for full browser E2E checks when hypermedia flows warrant it.
- **Native HTML before JS**: Prefer `<dialog>`, Popover API, `<details>`, and CSS transitions over client scripts; vendor Alpine.js only when one screen genuinely needs isolated client state.
- **Real-time alternative (Datastar v1)**: When building SSE-heavy live dashboards, consider `starfederation/datastar-go` plus Datastar v1 (~12 KB) to replace HTMX and Alpine with backend-driven signals.

### Layout and safety

- **Templates**: Copy [layout.templ.template](templates/layout.templ.template), [home.templ.template](templates/home.templ.template), [styles.css](templates/styles.css), [server.go.template](templates/server.go.template), [server_test.go.template](templates/server_test.go.template), and [air.toml](templates/air.toml).
- **Ignore and Git attributes**: Add `*_templ.go` and `static/vendor/` to `.ignore`, and `*.templ text eol=lf` plus image binary entries (`*.png`, `*.jpg`, `*.webp` `binary`) to `.gitattributes`.
- **Asset separation**: Keep authored CSS in `assets/` and only compiled or vendored output in `static/`, because `//go:embed static` ships the whole directory in the binary.
- **CSRF and CSP**: Wrap state-changing routes with `net/http.CrossOriginProtection`, set `<meta name="htmx-config" content='{"includeIndicatorStyles": false}'/>`, and send strict HTML CSP headers (`default-src 'self'`, `style-src 'self'`, `script-src 'self'`).

## Workflow

### 1. Pin `templ`, generate, and build styles

```bash
go get github.com/a-h/templ@latest
go get -tool github.com/a-h/templ/cmd/templ@latest
go tool templ generate
# compile Tailwind CSS v4 standalone once pinned in mise.toml:
tailwindcss -i assets/styles.css -o static/app.css --minify
```

### 2. Test rendered HTML and HTMX fragments offline

- Assert full-page renders (`GET /`), partial HTMX responses (`GET /partials/greeting`), `CrossOriginProtection` `403` refusals, and embedded `/static/` cache headers using `httptest.NewRecorder()`.
- Run `air` during local development for automatic `templ generate` and rebuilds ([air.toml](templates/air.toml)).

## Documentation

- [templ](https://templ.guide/)
- [HTMX](https://htmx.org/)
- [Tailwind CSS](https://tailwindcss.com/docs/installation/tailwind-cli)
- [Datastar](https://data-star.dev/)
- Companion guides: [http-api](../http-api/GUIDE.md), [security-and-auth](../security-and-auth.md), [cli](../cli/GUIDE.md).
