---
name: playwright
description: "Automate browsers/E2E tests via Playwright: screenshots, traces."
---

# Playwright

Browser automation and E2E testing ([docs](https://playwright.dev/python/docs/intro)) for Go and Python web apps.

[go/testing](../../go/references/testing.md) and [python/testing](../../python/references/testing/GUIDE.md) own backend test structure and fixtures.

## Workflow

### 1. Match tool to surface and pin packages

- Use [xh](../../engineering/references/http-probing.md) for pure HTTP/JSON diagnostics and Playwright for layout, viewports, interactive states, or a11y with semantic locators.
- In Go repos, pin `"npm:playwright"` in `mise.toml` with `NODE_PATH="$(mise where npm:playwright)/node_modules"`, importing `'playwright/test'` (not `@playwright/test`).
- In Python web repos, pin Playwright in `uv.lock` and install Chromium, reporting missing OS libs instead of running privileged `install-deps`.

```bash
# Go web repos (mise-pinned npm:playwright, no package.json):
NODE_PATH="$(mise where npm:playwright)/node_modules" env -u NO_COLOR playwright test --config tests/playwright.config.mjs
# Python web repos:
UV_MALWARE_CHECK=1 uv add --dev playwright pytest-playwright pytest-timeout
uv run playwright install chromium
# outside Playwright repos:
UV_MALWARE_CHECK=1 uvx --preview-features malware-check --exclude-newer '2 days' --from 'playwright==<version>' playwright --help
```

### 2. Record, capture, and inspect visually

- Capture desktop (`1440,900`) and mobile (`390,844`) PNGs and inspect visually across all [web-frontend](../SKILL.md) states.
- Tab-focus skip links before asserting `>= 44x44px` expansion, and scope `>= 24x24px` target assertions to visible controls.

```bash
uv run playwright screenshot --viewport-size=1440,900 --full-page <url> <desktop.png>
uv run playwright screenshot --viewport-size=390,844 --full-page <url> <mobile.png>
uv run playwright codegen --target python-pytest <url>
uv run playwright pdf <url> <file>
```

### 3. Wire opt-in `test:e2e` and inspect traces

- Keep default `test` offline and wire browser suites in `[tasks."test:e2e"]` (or `[tasks."test:browser"]` in Go, filtering `-m "not integration and not e2e"` in Python).
- Serve the app on `127.0.0.1:0` (compiled Go binary or Granian fixture) and clear `NO_COLOR` when Playwright emits color-mismatch warnings.
- Remove `.playwright-cli/` after optional `playwright-cli` debug sessions.

```bash
uv run --locked pytest -q -m e2e --browser chromium --tracing retain-on-failure --screenshot only-on-failure --timeout=120
uv run playwright trace open <trace.zip>
```

## Gotchas

- **Authorization boundaries**: Never reuse personal profiles or cookies, create accounts, accept terms, hit staging or prod unapproved, or bypass login, MFA, or CAPTCHA.
- **Share `~/.cache/ms-playwright`**: Never run `playwright uninstall` in teardown. Clean temp profiles and passing artifacts only, and reinstall Chromium after upgrades.
- **Lighthouse budgets**: Pin `npm:lighthouse` to gate `CLS <= 0.1`, a11y/best-practices `>= 95`, and public SEO `>= 95` in `test:lighthouse:local` and `test:deployed`.
- **Fallback for `aube` blocks**: Inspect `aube` trust blocks on `chromium-bidi` before narrowing `trust_policy_excludes`, or use [chrome-devtools](chrome-devtools.md) `lighthouse_audit`.
