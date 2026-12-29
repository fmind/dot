---
name: web-ui
description: "Build server-rendered Go web UIs with stripped-down GOTH (templ, vendored HTMX, Tailwind v4, embed.FS, zero custom JS)."
---

# Go Web UI (GOTH)

Build server-rendered HTML apps as one static Go binary using `templ`, vendored HTMX, standalone Tailwind v4, and native HTML with zero Node.js or custom JS.

## Defaults

### Stripped-down GOTH stack

- **Templates (`a-h/templ`)**: Pin `templ` CLI in project `mise.toml` (`"aqua:a-h/templ"`) and add `github.com/a-h/templ` to `go.mod`.
- **Hypermedia (HTMX vendored)**: Commit pinned HTMX under `static/vendor/htmx.min.js` and serve via `//go:embed static` with SHA-256 `?v=<hash>` cache busting.
- **Styling (Tailwind CSS v4 standalone)**: Pin `github:tailwindlabs/tailwindcss` (or `tailwind-cli-extra` for DaisyUI/Typography) in `mise.toml` with zero Node.
- **Native HTML before JS**: Prefer `<dialog>`, Popover API, `<details>`, and CSS transitions, vendoring Alpine.js only when one screen needs isolated client state.
- **i18n and E2E**: Add `golang.org/x/text` for multi-language sites and Playwright for browser E2E checks when flows warrant it.

### Opt-in desktop GUI (Wails v3)

- **When to adopt**: Use `wailsapp/wails/v3` (`pkg/application`) only for native windows, tray icons, file dialogs, or zero open TCP ports.
- **Zero-Node wiring**: Copy [desktop.go.template](templates/desktop.go.template) and [desktop_test.go.template](templates/desktop_test.go.template) under `cmd/<slug>/`.
- **No global `wails3`**: Pass `NewUIHandler(logger)` directly to `AssetOptions.Handler` inside `application.New`.
- **Build tags and CGO**: Production builds need CGO, OS dev libs (`libgtk-4-dev` and `libwebkitgtk-6.0-dev`, `-tags gtk3` fallback, Xcode CLT), and native CI runners.
- **Headless CI tag**: `-tags purego` compiles without native GTK dev headers (calling GTK panics in `gtk_get_major_version()` without shared libs at runtime).
- **Server tag**: `-tags server` exposes HTTP on `localhost:8080` with a loopback `Host` guard returning `403`.

```bash
go test -tags server,purego -race -count=1 ./...
```

### Layout and safety

- **Templates**: Copy [layout.templ.template](templates/layout.templ.template), [home.templ.template](templates/home.templ.template), [styles.css](templates/styles.css), [server.go.template](templates/server.go.template), and [server_test.go.template](templates/server_test.go.template).
- **Ignore and attributes**: Add `*_templ.go` and `static/vendor/` to `.ignore`, plus `*.templ text eol=lf` to `.gitattributes`.
- **Asset separation**: Keep authored CSS in `assets/` and compiled or vendored output in `static/`.
- **Large media**: Use `//go:embed static` only for small trees, serving media-heavy assets via `os.OpenRoot("static")`, `http.ServeContent`, and a SHA-256 manifest.
- **CSRF and headers**: Follow [web-frontend](../../../web-frontend/SKILL.md) and [tailwind](../../../web-frontend/references/tailwind.md), wrapping mutations with `net/http.CrossOriginProtection` plus `COOP`/`CORP` `same-origin`.
- **HTMX and nonce CSP**: Set `htmx-config` (`allowEval`, `allowScriptTags`, `inlineScriptNonce`) and issue nonces with `templ.WithNonce` / `templ.GetNonce`.

## Workflow

### 1. Pin `templ`, generate, and build styles

```bash
go get github.com/a-h/templ@<version>
templ generate
templ fmt .
tailwindcss -i assets/styles.css -o static/app.css --minify
```

### 2. Test rendered HTML and HTMX fragments offline

- Assert full renders (`GET /`), HTMX partials (`GET /partials/greeting`), `CrossOriginProtection` `403`, and `/static/` headers via `httptest.NewRecorder()`.
- Pair `tailwindcss --watch` with `templ generate --watch --cmd="go run ./cmd/<slug>"` for local reload (add `--proxy="http://localhost:8080"` for auto-refresh).
