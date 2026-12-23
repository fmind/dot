---
name: playwright
description: "Automate browsers/E2E tests via Playwright: screenshots, traces."
---

# Playwright

Browser automation and E2E testing for Go and Python web apps.

[go/testing](../../go/references/testing/GUIDE.md) and [python/testing](../../python/references/testing/GUIDE.md) own backend test structure and fixtures.

## Workflow

### 1. Match tool to surface and pin packages

- Use [xh](../../full-review/references/http-probing.md) for pure HTTP/JSON diagnostics.
- Use Playwright when visual layout, responsive viewports, interactive states, or accessibility matter, targeting semantic roles and labels.
- In Go web repos, pin `"npm:playwright"` in `mise.toml` and pass `NODE_PATH="$(mise where npm:playwright)/node_modules"` so tests run without a project `package.json`.
- In Python web repos, pin Playwright in `uv.lock` and install Chromium, reporting missing OS libraries instead of running privileged `install-deps`.

```bash
# Go web repos (mise-pinned npm:playwright, no package.json):
NODE_PATH="$(mise where npm:playwright)/node_modules" env -u NO_COLOR playwright test --config tests/playwright.config.mjs
# Python web repos:
uv add --dev playwright pytest-playwright pytest-timeout
uv run playwright install chromium
# outside Playwright repos:
uvx --from 'playwright==<version>' playwright --help
```

### 2. Record, capture, and inspect visually

- Capture desktop (`1440,900`) and mobile (`390,844`) PNGs, and inspect them visually across all [web-frontend](../SKILL.md) states.
- Tab-focus skip links before asserting `>= 44x44px` expansion, and scope `>= 24x24px` target assertions to visible controls.

```bash
uv run playwright screenshot --viewport-size=1440,900 --full-page <url> <desktop.png>
uv run playwright screenshot --viewport-size=390,844 --full-page <url> <mobile.png>
# record tests or export PDF:
uv run playwright codegen --target python-pytest <url>
uv run playwright pdf <url> <file>
```

### 3. Wire opt-in `test:e2e` and inspect traces

- Keep default `test` offline and wire browser suites in `[tasks."test:e2e"]` (or `[tasks."test:browser"]` in Go repos, filtering `-m "not integration and not e2e"` in Python).
- Serve the app on an ephemeral `127.0.0.1:0` loopback socket (compiled Go binary or Granian fixture) and clear `NO_COLOR` when Playwright emits color-mismatch warnings.
- Remove `.playwright-cli/` after any live CLI debug session.

```bash
uv run --locked pytest -q -m e2e --browser chromium --tracing retain-on-failure --screenshot only-on-failure --timeout=120
# optional inspect failed trace (or show-trace for GUI):
uv run playwright trace open <trace.zip>
# optional live CLI debug (then detach/close):
uv run playwright cli attach <session>
```

## Gotchas

- **Respect authorization boundaries**: Never reuse personal browser profiles or cookies, create accounts, accept terms, hit staging or prod unapproved, or bypass login, MFA, or CAPTCHA.
- **Share `~/.cache/ms-playwright`**: Never run `playwright uninstall` in teardown, clean up only temp profiles and passing artifacts, and rerun Chromium install after upgrades.
- **CLI Lighthouse budgets**: Pin `npm:lighthouse` beside Playwright to gate `CLS <= 0.1`, a11y and best-practices `>= 95`, and public-route SEO `>= 95` per [floors](floors.md) in `test:lighthouse:local` and `test:deployed`.
- **Fallback for `aube` blocks**: Inspect any mise `aube` trust-downgrade block on transitive `chromium-bidi` before adding a narrow `trust_policy_excludes` entry, or use [chrome-devtools](chrome-devtools.md) `lighthouse_audit`.

## Official Skills

- Upstream: `microsoft/playwright-cli` (`playwright-cli` only), avoiding overlapping-trigger `openai/skills` `playwright` installs per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md).
- Audit `allowed-tools` on bundled CLI skills before approving broad `npx` or `npm` prefixes.

## Documentation

- [Playwright for Python](https://playwright.dev/python/docs/intro)
- [Playwright release notes](https://playwright.dev/python/docs/release-notes)
- [Playwright GitHub releases](https://github.com/microsoft/playwright-python/releases)
- [pytest plugin](https://playwright.dev/python/docs/test-runners)
- [Trace Viewer](https://playwright.dev/python/docs/trace-viewer)
- [go/web-ui](../../go/references/web-ui/GUIDE.md)
- [python/foundation](../../python/references/foundation/GUIDE.md)
- [chrome-devtools](chrome-devtools.md)
- [performance](../../python/references/performance.md)
