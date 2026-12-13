---
name: playwright
description: "Automate browsers/E2E tests via Playwright: screenshots, traces."
---

# Playwright

Browser automation and E2E testing. [python/testing](../../python/references/testing/GUIDE.md) owns test structure and fixtures.

## Workflow

### 1. Match tool to surface and pin packages

- Use [xh](../../full-review/references/http-probing.md) for pure HTTP/JSON diagnostics, and use Playwright whenever UI rendering, visual layout, responsive viewports, interactive states (empty, loading, error, populated), or accessibility matter (target semantic roles and labels, asserting state after every action).
- Pin Playwright packages in `uv.lock` and install Chromium, reporting missing OS libraries instead of running privileged `install-deps` (outside Playwright repos, run `UV_MALWARE_CHECK=1 uvx --preview-features malware-check --from 'playwright==<version>' playwright` after installing `chromium`).

```bash
UV_MALWARE_CHECK=1 uv add --dev --preview-features malware-check playwright pytest-playwright pytest-timeout
uv run playwright install chromium
```

### 2. Record, capture, and inspect visually

- Capture desktop (`1440,900`) and mobile (`390,844`) PNGs, inspect captured images visually across all [web-frontend](../SKILL.md) states, Tab-focus skip links before asserting `>= 44x44px` expansion, and scope `>= 24x24px` target assertions to visible controls.

```bash
uv run playwright screenshot --viewport-size=1440,900 --full-page <url> <desktop.png>
uv run playwright screenshot --viewport-size=390,844 --full-page <url> <mobile.png>
# record tests or export PDF:
uv run playwright codegen --target python-pytest <url>
uv run playwright pdf <url> <file>
```

### 3. Wire opt-in `test:e2e` and inspect traces

- Keep default `test` filtering `-m "not integration and not e2e"`, add `[tasks."test:e2e"]`, and serve the ASGI app on an ephemeral `127.0.0.1:0` loopback socket inside a `tests/e2e/conftest.py` thread or uvicorn-free Granian fixture.
- Inspect failed traces via `uv run playwright trace open <trace.zip>` (`trace --help` subcommands, `trace close`, or `show-trace` for GUI), or debug live with `--playwright-debug=cli -s` plus `uv run playwright cli attach <session>` (then `detach` or `close` and remove `.playwright-cli/`).

```bash
uv run --locked pytest -q -m e2e --browser chromium --tracing retain-on-failure --screenshot only-on-failure --timeout=120
```

## Gotchas

- **Respect authorization boundaries**: Testing never authorizes reusing personal browser profiles or cookies, creating accounts, accepting terms, hitting staging or prod unapproved, or bypassing login, MFA, or CAPTCHA.
- **Share `~/.cache/ms-playwright`**: Install only needed browsers, never run `playwright uninstall` in teardown (other projects share the cache), clean up only temp profiles and passing-run artifacts, and rerun `uv run playwright install chromium` after upgrades.
- **CLI Lighthouse and live deploy smokes**: Pin `npm:lighthouse` beside Playwright for automated CWV and a11y budgets (`test:lighthouse:local` and `test:deployed` gating `CLS <= 0.1`, a11y and best-practices `>= 95`, public-route SEO `>= 95` per [web-frontend](../SKILL.md)). Inspect any mise `aube` trust-downgrade block on transitive `chromium-bidi` before adding a narrow `trust_policy_excludes` entry, or use [chrome-devtools](chrome-devtools.md) `lighthouse_audit`.

## Official Skills

- Upstream: `microsoft/playwright-cli` (`playwright-cli` only). Avoid overlapping-trigger `openai/skills` `playwright` installs per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md), and audit `allowed-tools` on bundled CLI skills (`playwright <1.64` and `playwright-cli <0.1.22` pre-approve broad `npx` and `npm`).

## Documentation

- [Playwright for Python](https://playwright.dev/python/docs/intro) ([release notes](https://playwright.dev/python/docs/release-notes), [GitHub releases](https://github.com/microsoft/playwright-python/releases))
- [pytest plugin](https://playwright.dev/python/docs/test-runners)
- [Trace Viewer](https://playwright.dev/python/docs/trace-viewer)
- Companion skills: [python/foundation](../../python/references/foundation/GUIDE.md), [chrome-devtools](chrome-devtools.md) (accessibility, Lighthouse, and performance audits), [performance](../../python/references/performance.md) (load, not browser, testing).
