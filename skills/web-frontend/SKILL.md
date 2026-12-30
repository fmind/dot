---
name: web-frontend
description: "Build browser UIs with HTML, CSS, JS, and standalone Tailwind. Test and debug via Playwright and Chrome DevTools."
---

# Web Frontend

Build calm browser UIs with native HTML, CSS, and vanilla JS, defaulting to `~/.agents/DESIGN.md` and [humanize](../humanize/SKILL.md) unless a brand exists.

Use native CSS for simple pages, [standalone Tailwind](references/tailwind.md) beyond one stylesheet, and preserve existing stacks.

For Go hypermedia apps, pair with [go/web-ui](../go/references/web-ui.md). For TypeScript-required runtimes, follow [fmind-repositories](../fmind-repositories/SKILL.md).

## Workflow

### 1. Apply design system, native primitives, and floors

- Classify the surface with [ui-design](references/ui-design.md), freeze public copy before authoring markup, and copy `~/.agents/themes/css/fmind.css` unchanged.
- Prefer native `<details>`, `<dialog>` (`showModal()` with Esc and close-button fallbacks), Popover, subgrid, container queries, and CSS nesting.
- Enforce security headers, CSP, cookies, and SRI per [web-security](../engineering/references/web-security.md), `<meta name="color-scheme">`, and `prefers-reduced-motion`.
- Enforce `>= 24x24px` targets (`>= 44x44px` skip links) and SEO meta, `robots.txt`, `sitemap.xml`, plus nonced JSON-LD matching visible copy on public routes.
- On private routes, send `noindex` plus `Cache-Control: private, no-store` and never soft-`200` errors.

### 2. Verify live in a real browser

- Inspect empty, loading, error, and populated states at `1440x900` and `390x844` via [chrome-devtools](references/chrome-devtools.md), checking `scrollWidth <= innerWidth`.
- Run a Lighthouse audit and a CWV/CLS trace, ship `<link rel="icon">`, and verify `@font-face` (`document.fonts`) or fallbacks.
- Confirm zero console errors, `>= 4.5:1` text and `>= 3:1` control contrast, and visible `:focus-visible`.
- Gate public sites with `fmind-review-uiux` (captures plus templates) and `fmind-review-human` (visible copy) before delivery.

## Task guides

<!-- guides:start -->

- [chrome-devtools](references/chrome-devtools.md): Debug Chrome via DevTools MCP/CLI: screenshots, console, network, CWV/Lighthouse, accessibility.
- [playwright](references/playwright.md): Automate browsers and E2E tests via Playwright in Go (primary) and Python.
- [tailwind](references/tailwind.md): Compile standalone Tailwind CSS in Go GOTH and Python web apps via mise without Node.
- [ui-design](references/ui-design.md): Design calm, high-clarity websites: surface modes, type hierarchy, copy firewall, page patterns, and AI UX.

<!-- guides:end -->

## Documentation

- [engineering/web-security](../engineering/references/web-security.md)
- [go/web-ui](../go/references/web-ui.md)
- [python/fastapi](../python/references/fastapi.md)
- [vendor-skills](../agent-harnesses/references/vendor-skills.md)
