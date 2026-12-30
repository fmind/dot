---
name: playwright
description: "Automate browsers and E2E tests via Playwright in Go (primary) and Python."
---

# Playwright

Browser automation and E2E testing ([docs](https://playwright.dev/docs/intro)) for Go and Python web apps.

[go/testing](../../go/references/testing.md) and [python/testing](../../python/references/testing.md) own backend test structure and fixtures.

## Workflow

### 1. Go Web Repos (Primary, zero `package.json`)

- Pin `"npm:playwright"` in `mise.toml` and resolve `NODE_PATH="$(mise where npm:playwright)/node_modules"`.
- Import `'playwright/test'` (not `@playwright/test`) in `tests/*.spec.mjs`.
- Serve the compiled Go binary on `127.0.0.1:0` (or `webServer` in `tests/playwright.config.mjs`) and wire into `[tasks."test:e2e"]`, keeping `mise run test` offline.

```bash
NODE_PATH="$(mise where npm:playwright)/node_modules" playwright install chromium
NODE_PATH="$(mise where npm:playwright)/node_modules" env -u NO_COLOR playwright test --config tests/playwright.config.mjs
```

### 2. Python Web Repos (Client Fallback)

- Add `playwright` and `pytest-playwright` to dev deps, install Chromium, mark tests `@pytest.mark.e2e`, and keep default `pytest` filtered (`-m "not e2e"`).

```bash
UV_MALWARE_CHECK=1 uv add --dev playwright pytest-playwright
uv run playwright install chromium
uv run --locked pytest -q -m e2e --browser chromium --tracing retain-on-failure --screenshot only-on-failure
```

### 3. Capture and inspect visually

- Use [xh](../../engineering/references/http-probing.md) for pure HTTP/JSON checks and Playwright for layout, interactive states, or a11y with semantic locators.
- Capture desktop (`1440,900`) and mobile (`390,844`) PNGs, and Tab-focus skip links before checking `>= 44x44px` expansion.
- Inspect traces via `playwright show-trace <trace.zip>`.

## Gotchas

- **Authorization boundaries**: Never reuse personal profiles or cookies, create accounts, accept terms, hit staging or prod unapproved, or bypass login, MFA, or CAPTCHA.
- **Share `~/.cache/ms-playwright`**: Never run `playwright uninstall` in teardown.
- Clean temp profiles and passing artifacts only, and report missing OS libs instead of running `sudo` `install-deps`.
- **Lighthouse budgets**: Pin `npm:lighthouse` (or use [chrome-devtools](chrome-devtools.md)) to gate `CLS <= 0.1`, a11y/best-practices `>= 95`, and public SEO `>= 95`.
