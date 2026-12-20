---
name: web-frontend
description: "Build browser UIs with HTML, CSS, JS, and Tailwind. Test and debug via Playwright and Chrome DevTools."
---

# Web Frontend

Build calm browser UIs with native HTML, CSS, and JS, defaulting to `~/.agents/DESIGN.md` and [humanize](../humanize/SKILL.md) unless a brand exists.

Use native CSS for simple pages, [standalone Tailwind](references/tailwind.md) beyond one stylesheet, and preserve existing stacks ([python](../python/SKILL.md) for backends, [playwright](references/playwright.md) for E2E).

## Workflow

### 1. Apply the design system

- Follow `~/.agents/DESIGN.md` (one primary CTA, flat hierarchy, minimal chrome) and copy `~/.agents/themes/css/fmind.css` unchanged ([tailwind](references/tailwind.md) for Tailwind or daisyUI).

```bash
npx --yes @google/design.md@0.5.0 lint ~/.agents/DESIGN.md
# export tokens (dtcg, css-tailwind, css-vars):
npx --yes @google/design.md@0.5.0 export --format css-vars ~/.agents/DESIGN.md
```

### 2. Use native primitives and guidance

- Prefer `<details>` (keep chevron if hiding marker), `<dialog>` (`dialog.showModal()` for modals), non-modal Popover, Invoker Commands (`command`/`commandfor`, never with `popovertarget`), subgrid, container queries, and CSS nesting.
- Compile CSS via [standalone Tailwind](references/tailwind.md) (zero Node, ~1 KB gzip), and enforce security, SEO, a11y, copy, and browser baselines per [floors](references/floors.md).

```bash
# search, retrieve, or scan web platform guidance:
DISABLE_TELEMETRY=1 npx --yes modern-web-guidance@1.0.5 search "<topic>"
DISABLE_TELEMETRY=1 npx --yes modern-web-guidance@1.0.5 retrieve "<id>[,<id>]"
DISABLE_TELEMETRY=1 npx --yes modern-web-guidance@1.0.5 legacy-scan "<path>"
```

### 3. Verify live in a real browser

- Inspect empty, loading, error, and populated states at `1440x900` and `390x844` via [chrome-devtools](references/chrome-devtools.md) (`scrollWidth <= innerWidth`), plus `lighthouse_audit` and a CWV/CLS trace.
- Ship `<link rel="icon">`, verify `@font-face` (`document.fonts`) or system fallbacks, and confirm zero console errors, `>= 4.5:1` text and `>= 3:1` control contrast, and keyboard focus (`fmind-review-uiux`).

## Task guides

<!-- guides:start -->

- [chrome-devtools](references/chrome-devtools.md): Debug Chrome via DevTools MCP/CLI: screenshots, console, network, CWV/Lighthouse, accessibility.
- [playwright](references/playwright.md): Automate browsers/E2E tests via Playwright: screenshots, traces.
- [tailwind](references/tailwind.md): Compile standalone Tailwind CSS in Python web apps via mise without Node.

<!-- guides:end -->

## Official Skills

- Upstream: `GoogleChrome/modern-web-guidance` ([vendor-skill policy](../agent-harnesses/references/vendor-skills.md)).

## Documentation

- [Surface, a11y, security, and browser baselines](references/floors.md)
- [Modern Web Guidance](https://developer.chrome.com/docs/modern-web-guidance)
- [modern-web-guidance](https://github.com/GoogleChrome/modern-web-guidance) ([npm](https://registry.npmjs.org/modern-web-guidance))
- [Tailwind releases](https://github.com/tailwindlabs/tailwindcss/releases)
- Adapted rules: [frontend-design](https://github.com/anthropics/skills/blob/ca45fc496a3436251f191354091d557da31c15b5/skills/frontend-design/SKILL.md) (Apache-2.0), [taste-skill](https://github.com/Leonxlnx/taste-skill/blob/12af471f627f866411b4bd785b19646d3672784c/skills/taste-skill/references/app-screens.md) (MIT)
- Companion skills: [write/html](../write/references/html/GUIDE.md), [write/mockups](../write/references/mockups/GUIDE.md), [python/foundation](../python/references/foundation/GUIDE.md).
