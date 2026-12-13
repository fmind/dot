# Black-Box Acceptance Specs (Allure 3 HTML)

Use `tests/acceptance/` as the black-box acceptance layer on Python apps, CLIs, APIs, and agents (keep flat `tests/` on tiny utilities). `pytest` writes Allure results to gitignored `.cache/allure-results/`, and Allure 3 compiles one single-file HTML spec at gitignored `spec/index.html`.

## Two-Layer Layout

- **Design docs**: `README.md` owns setup, while [spec-prd](../../../../docs/references/spec-prd.md) and [adr-rfc](../../../../docs/references/adr-rfc.md) own non-goals and decisions. Never duplicate Markdown scenario trees or `.feature` files.
- **Unit & contract tests (`tests/test_<module>.py`)**: keep fast unit, boundary, error-path, and property tests in plain `pytest`, isolated via `--ignore=tests/acceptance`.
- **Black-box acceptance tests (`tests/acceptance/`)**: exercise only public boundaries (CLI subprocess, loopback server, `TestClient`, public API) against temp stores. Avoid duplicating unit option matrices, and block internal `monkeypatch` via [conftest.py](../templates/conftest.py).

## Authoring Clear, Navigable Specs

1. **Structure capabilities**: set `pytestmark = allure.feature("...")` per module (add `@allure.epic(...)` on multi-domain apps), `@allure.story(...)` and `@allure.tag(...)` on capability classes, and `@allure.title(...)` on test methods and key fixtures.
1. **Write concise prose & steps**: put short Markdown contracts in docstrings, and use `@allure.step(...)` or `with allure.step(...):` only for reusable domain actions or multi-phase journeys.
1. **Parametrize & mask safely**: put matrices in `@pytest.mark.parametrize(..., ids=...)` and interpolate safe `{param}` into `@allure.title("... ({param})")`.
1. **Protect sensitive inputs**: use synthetic fixtures, keep them out of titles and node IDs, and call `allure.dynamic.parameter("token", token, mode=allure.parameter_mode.MASKED)` (raw `.cache/allure-results/*.json` stays unmasked on disk).
1. **Attach concise boundary evidence** (keep attachments small since single-file HTML starts near 1.5 MB):
   - `allure.attachment_type.JSON` for payloads and CLI `--json`, and `allure.attachment_type.CSV` for tables.
   - `"application/vnd.allure.http+json"` (`extension="json"`) for HTTP exchanges (mask secret headers with `"__ALLURE_REDACTED__"`).
   - `"text/markdown"` (`extension="md"`) for CLI outcomes, `"application/vnd.allure.diagrams.mermaid"` (`extension="mmd"`) for flows, and `allure.attachment_type.PNG` for UI screenshots.
1. **Link code & provenance**: copy [conftest.py](../templates/conftest.py) into `tests/acceptance/conftest.py` (replace `<slug>`) for commit-pinned links, the `monkeypatch` ban, and `environment.properties`. Add `--allure-link-pattern issue:https://github.com/<owner>/<slug>/issues/{}` for `@allure.issue("42")`.
1. **Gitignore & secret-scan outputs**: gitignore `.cache/allure-results/` and `spec/`, add `spec` to `mise run clean`, and exclude `"spec"` when `dprint.jsonc` lists explicit excludes. Never allowlist `^\.cache/` or `^spec/` in `.betterleaks.toml` ([betterleaks](../../../../code-security/references/betterleaks.md#gotchas)).

## Setup, Viewing, & CI Delivery

- **Dependencies & typing**: run `UV_MALWARE_CHECK=1 uv add --group dev --preview-features malware-check allure-pytest`, and ignore `rules.dynamic-function-decorator-return` under `[[tool.ty.overrides]]` for `tests/acceptance/**`.
- **Project-pinned HTML reports**: keep `mise run test:acceptance` Python-only in repos that only need `pytest` results. To compile single-file HTML specs locally or in CI, pin `node` and `"npm:allure"` in the adopting repo's `mise.toml` (not global), copy [allurerc.yaml](../templates/allurerc.yaml), and wire `[tasks.spec]` to `NO_UPDATE_NOTIFIER=1 allure generate --clean --output spec .cache/allure-results` (on managed workstations, `allure-spec --no-run --no-open` wraps `allure` with the same defaults and strips Allure 3's hardcoded Google Analytics tag before sharing).
  - Upload `spec/index.html` or mount it per [mounted portals](../../../../docs/references/site/references/configuration.md#mounted-portals).
- **PR deltas & agent queries**: cache `.cache/history.jsonl` on `main` for transition badges, append `NO_UPDATE_NOTIFIER=1 allure log .cache/allure-results --group-by feature --all-steps` to `$GITHUB_STEP_SUMMARY`, and use `allure agent inspect` / `allure agent query` for agent reads.

```toml
# mise.toml (acceptance overlay; wire test:acceptance into tasks.all once tests exist)
[tasks.all]
alias = "a"
description = "Check, test (unit + acceptance), and build without rewriting source files"
run = [{ task = "check" }, { task = "test" }, { task = "test:acceptance" }, { task = "build" }]

[tasks.test]
alias = "t"
description = "Run offline unit tests isolated from acceptance specs"
env.TZ = "UTC"
run = 'uv run --locked pytest --ignore=tests/acceptance -m "not integration and not e2e"'

[tasks."test:acceptance"]
description = "Run offline black-box acceptance tests and write Allure results to .cache/allure-results"
env.TZ = "UTC"
run = 'uv run --locked pytest -m "not integration and not e2e" tests/acceptance --alluredir=.cache/allure-results --clean-alluredir --allure-no-capture'

[tasks.spec]
description = "Build the single-file Allure HTML acceptance report in spec/"
run = "NO_UPDATE_NOTIFIER=1 allure generate --clean --output spec .cache/allure-results"
```

Sources: [Allure pytest](https://allurereport.org/docs/pytest/) · [Allure 3](https://allurereport.org/docs/v3/) · [pytest parametrization](https://docs.pytest.org/en/stable/how-to/parametrize.html).
