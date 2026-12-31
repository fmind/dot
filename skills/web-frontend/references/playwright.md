---
name: playwright
description: "Automate browsers and E2E tests via Playwright in Go (primary) and Python."
---

# Playwright

Browser automation and E2E testing ([docs](https://playwright.dev/docs/intro)) for Go and Python web apps.

[go/testing](../../go/references/testing.md) and [python/testing](../../python/references/testing.md) own backend test structure and fixtures.

## Workflow

### 1. Go web repos (primary, zero `package.json`)

- Pin `"npm:playwright"` in `mise.toml` and resolve `NODE_PATH="$(mise where npm:playwright)/node_modules"`.
- Use CommonJS (`tests/*.spec.cjs`, `tests/playwright.config.cjs`, `const { test, expect } = require('playwright/test')`, not `@playwright/test`), because ESM `.mjs` ignores `NODE_PATH` and fails with `ERR_MODULE_NOT_FOUND`.
- Serve the compiled Go binary on `127.0.0.1:0` (or `webServer` in `tests/playwright.config.cjs`) and wire into `[tasks."test:e2e"]`, keeping `mise run test` offline.

```bash
NODE_PATH="$(mise where npm:playwright)/node_modules" playwright install chromium
NODE_PATH="$(mise where npm:playwright)/node_modules" env -u NO_COLOR playwright test --config tests/playwright.config.cjs
```

### 2. Python web repos (client fallback)

- Add `playwright` and `pytest-playwright` to dev deps, install Chromium, mark tests `@pytest.mark.e2e`, and keep default `pytest` filtered (`-m "not e2e"`).

```bash
UV_MALWARE_CHECK=1 uv add --dev playwright pytest-playwright
uv run playwright install chromium
uv run --locked pytest -q -m e2e --browser chromium --tracing retain-on-failure --screenshot only-on-failure
```

### 3. Capture and inspect visually

- Use [xh](../../engineering/references/http-probing.md) for pure HTTP/JSON checks and Playwright for layout, interactive states, or a11y with semantic locators across [web-frontend](../SKILL.md#2-verify-live-in-a-real-browser) viewports and skip-link targets.
- Inspect traces via `playwright show-trace <trace.zip>`.

## Gotchas

- **Authorization boundaries**: Never reuse personal profiles or cookies, create accounts, accept terms, hit staging or prod unapproved, or bypass login, MFA, or CAPTCHA.
- **Share `~/.cache/ms-playwright`**: Never run `playwright uninstall` in teardown.
- **Safe teardown**: Clean temp profiles and passing artifacts only, reporting missing OS libs instead of running `sudo` `install-deps`.
- **Lighthouse CLI**: Pin `npm:lighthouse` (or use [chrome-devtools](chrome-devtools.md)) to gate budgets from [web-frontend](../SKILL.md#2-verify-live-in-a-real-browser).
