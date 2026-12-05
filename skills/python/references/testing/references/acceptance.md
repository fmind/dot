# Acceptance Specs & Allure Reports

Use `tests/acceptance/` as the default black-box behavioral spec layer on Python apps, CLIs, APIs, and agents (keep a flat `tests/` directory on throwaway scripts or tiny utilities). Add `allure-pytest` when extracting Markdown or Allure 3 HTML specs, and keep unit tests in plain `pytest` without Allure.

## Two-Layer Layout

- **Map & pre-build docs (`README.md`, `spec-prd`, `adr-rfc`)**: `README.md` owns purpose, setup, and architecture; [spec-prd](../../../../docs/references/spec-prd.md) and [adr-rfc](../../../../docs/references/adr-rfc.md) own non-goals, multi-PR proposals, and irreversible decisions. Never mirror scenario rules into separate Markdown spec trees or `.feature` files.
- **Unit & contract tests (`tests/test_<module>.py`, mirroring `src/<pkg>/`)**: keep low-level unit, boundary, error-path, and property tests flat under `tests/` in plain `pytest` and keep `mise run test` fast via `--ignore=tests/acceptance`.
- **Living acceptance specs (`tests/acceptance/`, black-box only)**: test only public boundaries (CLI subprocess, HTTP `TestClient`, public API) against real temp files or local stores with zero internal mocks.

## Authoring Expressive Specs (AI Spec-First Loop)

1. **Draft `@wip` specs first**: turn approved criteria ([spec-prd](../../../../docs/references/spec-prd.md)) into `tests/acceptance/` tests marked `@pytest.mark.wip` calling `pytest.skip("Planned: ...")`, then preview with `uv run --locked python tests/acceptance/report_acceptance.py --draft` before writing `src/`.
1. **Use all four primitives**:
   - **Module/class hierarchy**: declare `pytestmark = allure.feature("...")` once per module and `@allure.story("...")` on `class Test<Story>:` to avoid repeating decorators; name cases with `@allure.title("...")`.
   - **Executable examples**: put input/output matrices in `@pytest.mark.parametrize` (interpolated into `@allure.title("... {param}")`) so examples run as code and cannot drift.
   - **Concise GFM docstrings**: explain intent and invariants in short prose or bullets (Python 3.13+ dedents docstrings at compile time, so no custom `conftest.py` hook is needed; do not copy parametrized matrices into static docstring tables).
   - **Journeys & live evidence**: narrate steps with `with allure.step(...)` and attach real outputs or `@sla` JSON via `allure.attach(..., attachment_type=allure.attachment_type.JSON)`.
1. **Implement red -> green & audit**: remove `@pytest.mark.wip`, implement `src/`, wire `test:acceptance` into `tasks.all` once the first non-`@wip` spec exists (`pytest` exits `5` on empty selection), and run the [test-weakening diff audit](../GUIDE.md#workflow).

## Setup, Zero-Node Markdown, & Opt-In Allure 3 HTML

- **Install & script**: run `UV_MALWARE_CHECK=1 uv add --preview-features malware-check --dev 'allure-pytest>=2.16.2'`, register `wip` and `sla` markers under `strict = true` + `filterwarnings = ["error"]`, scope `[[tool.ty.overrides]]` (`include = ["tests/acceptance/**"]`, `rules.dynamic-function-decorator-return = "ignore"`) because `allure-pytest` decorators ship untyped, and copy [report_acceptance.py](../templates/report_acceptance.py) to `tests/acceptance/report_acceptance.py`.
- **Zero-Node Markdown (default)**: `report_acceptance.py` runs `pytest --allure-no-capture`, strips `host` labels and local repo/`HOME` paths from metadata, text, and valid JSON attachments, scans `.cache/allure-results` with `betterleaks`, writes `.cache/acceptance-spec.md`, and fails on any non-`@wip` failure or broken test (`--draft` allows all-`@wip` previews; `--output <path>` redirects Markdown).
- **Opt-in Allure 3 HTML (`--html`)**: on repos needing interactive stakeholder HTML, copy [allurerc.yaml](../templates/allurerc.yaml) (`singleFile: true`, `hideLabels`, `categories`, CEL `qualityGate`) and pin `"npm:allure" = "<version>"` in repo `mise.toml` (never unpinned `mise x`). `report_acceptance.py --html` probes `allure --version` upfront, compiles `.cache/allure-report/index.html`, and prints `allure log`; Allure 3 also ships `allure agent inspect` / `query` for structured agent views.
- **Opt-in CI & Zensical delivery**: on PRs, append `.cache/acceptance-spec.md` to `$GITHUB_STEP_SUMMARY`. For HTML builds, upload `.cache/allure-report/index.html` as an artifact or mount under `site/acceptance/index.html` after `zensical build --clean --strict` ([mounted portals](../../../../docs/references/site/references/configuration.md#mounted-portals); never commit generated files in `docs/` or publish private test data to public Pages). Persist `historyPath: .cache/history.jsonl` via CI cache/artifacts if enabling trends on `main`.

```toml
# mise.toml (acceptance overlay; wire test:acceptance into tasks.all once a non-@wip spec exists)
# [tools]
# "npm:allure" = "<version>"  # opt-in for --html only

[tasks.all]
alias = "a"
description = "Check, test (unit + acceptance), and build without rewriting source files"
run = ["mise run check", "mise run test", "mise run test:acceptance", "mise run build"]

[tasks.test]
alias = "t"
description = "Run offline unit tests isolated from acceptance specs"
env.TZ = "UTC"
run = 'uv run --locked pytest --ignore=tests/acceptance -m "not integration and not e2e"'

[tasks."test:acceptance"]
description = "Run implemented offline black-box acceptance specs"
run = 'uv run --locked pytest -m "not integration and not e2e and not wip" tests/acceptance'

[tasks."report:acceptance"]
description = "Run acceptance specs, sanitize, scan with betterleaks, and export Markdown (-- --html for Allure 3 HTML)"
run = "uv run --locked python tests/acceptance/report_acceptance.py"
```

Sources: [Allure pytest](https://allurereport.org/docs/pytest/) · [Allure 3](https://allurereport.org/docs/v3/) · [pytest parametrization](https://docs.pytest.org/en/stable/how-to/parametrize.html).
