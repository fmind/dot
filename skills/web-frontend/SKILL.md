---
name: web-frontend
description: "Build browser UIs with HTML, CSS, JS, and Tailwind. Test and debug via Playwright and Chrome DevTools."
---

# Web Frontend

Build calm browser UIs with native HTML, CSS, and JS, defaulting to `~/.agents/DESIGN.md` and [humanize](../humanize/SKILL.md) unless a brand exists.

Route offline Drive HTML prototypes and dashboards to [write/html](../write/references/html/GUIDE.md) and [write/mockups](../write/references/mockups.md).

Use native CSS for simple pages, [standalone Tailwind](references/tailwind.md) beyond one stylesheet, and preserve existing stacks.

For TypeScript-required runtimes, pin `biome`, `typescript-go`, and `node` in `mise.toml` with `node --test` and zero `npm install` (`fmind/pi-extensions`).

## Workflow

### 1. Apply design system, native primitives, and floors

- Classify the surface with [ui-design](references/ui-design.md), freeze public copy before authoring markup, and copy `~/.agents/themes/css/fmind.css` unchanged.
- Lint tokens with `npx --yes @google/design.md@<version> lint|export --format css-vars ~/.agents/DESIGN.md` before building custom themes.
- Query `DISABLE_TELEMETRY=1 npx --yes modern-web-guidance@<version> search|retrieve|legacy-scan <arg>` using one pinned version across all three commands.
- Prefer `<details>`, `<dialog>` (`showModal()`), Popover, subgrid, container queries, and CSS nesting.
- Pair Newly available `command`/`commandfor` (never with `popovertarget`) and `<dialog closedby>` with Esc and close-button fallbacks.
- Enforce security headers, CSP, cookies, and SRI per [web-security](../engineering/references/web-security.md), `<meta name="color-scheme">`, and `prefers-reduced-motion`.
- Enforce `>= 24x24px` targets (`>= 44x44px` skip links) and SEO meta, `robots.txt`, `sitemap.xml`, plus nonced JSON-LD matching visible copy on public routes.
- On private routes, send `noindex` plus `Cache-Control: private, no-store` and never soft-`200` errors.

### 2. Verify live in a real browser

- Inspect empty, loading, error, and populated states at `1440x900` and `390x844` via [chrome-devtools](references/chrome-devtools.md), checking `scrollWidth <= innerWidth`.
- Run `lighthouse_audit` and a CWV/CLS trace, ship `<link rel="icon">`, and verify `@font-face` (`document.fonts`) or fallbacks.
- Confirm zero console errors, `>= 4.5:1` text and `>= 3:1` control contrast, and visible `:focus-visible`.
- Gate public sites with `fmind-review-uiux` (captures plus templates) and `fmind-review-human` (visible copy) before delivery.

## Task guides

<!-- guides:start -->

- [chrome-devtools](references/chrome-devtools.md): Debug Chrome via DevTools MCP/CLI: screenshots, console, network, CWV/Lighthouse, accessibility.
- [design-mcp](references/design-mcp.md): Use Google Design MCP (Material Symbols, M3 palettes, fonts) and Google Stitch MCP (DESIGN.md prototypes and variants) in web projects.
- [playwright](references/playwright.md): Automate browsers/E2E tests via Playwright: screenshots, traces.
- [tailwind](references/tailwind.md): Compile standalone Tailwind CSS in Python and Go GOTH web apps via mise without Node.
- [ui-design](references/ui-design.md): Design calm, high-clarity websites: surface modes, type hierarchy, copy firewall, page patterns, and AI UX.

<!-- guides:end -->

## Documentation

- [engineering/web-security](../engineering/references/web-security.md)
- [go/web-ui](../go/references/web-ui/GUIDE.md)
- [python/fastapi](../python/references/fastapi/GUIDE.md)
- [vendor-skills](../agent-harnesses/references/vendor-skills.md)
