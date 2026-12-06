# Acceptance Specs & Allure Reports

Use `tests/acceptance/` as the default black-box spec layer on Python apps, CLIs, APIs, and agents (keep flat `tests/` on tiny utilities). Add `allure-pytest` for extracted Markdown or Allure 3 HTML specs, and keep unit tests in plain `pytest`.

## Two-Layer Layout

- **Map & design docs**: `README.md` owns setup/overview, while [spec-prd](../../../../docs/references/spec-prd.md) and [adr-rfc](../../../../docs/references/adr-rfc.md) own non-goals, proposals, and irreversible decisions. Never duplicate scenario rules into Markdown spec trees or `.feature` files.
- **Unit & contract tests (`tests/test_<module>.py`, mirroring `src/<pkg>/`)**: keep unit, boundary, error-path, and property tests in plain `pytest`, isolated from `tests/acceptance` via `--ignore=tests/acceptance`.
- **Living acceptance specs (`tests/acceptance/`, black-box only)**: call only public boundaries (CLI subprocess, HTTP `TestClient`, public API) against temp files or local stores with zero internal mocks.

## Authoring Expressive Specs (Spec-First Loop)

1. **Draft `@wip` specs first**: turn approved criteria ([spec-prd](../../../../docs/references/spec-prd.md)) into `tests/acceptance/` tests marked `@pytest.mark.wip` calling `pytest.skip("Planned: ...")`, then preview via `report_acceptance.py --draft` before writing `src/`.
1. **Use all four primitives**:
   - **Hierarchy**: set `pytestmark = allure.feature("...")` per module, `@allure.story("...")` on `class Test<Story>:`, and `@allure.title("...")` per case.
   - **Executable examples**: put input/output matrices in `@pytest.mark.parametrize` (interpolated into `@allure.title("... {param}")`) so examples cannot drift.
   - **Concise GFM docstrings**: state intent and invariants concisely (Python 3.13+ dedents docstrings at compile time, so no `conftest.py` hook is needed). Never copy parametrized tables into docstrings.
   - **Journeys, links & evidence**: narrate steps via `with allure.step(...)`, link issues/ADRs with `@allure.issue(...)` + `--allure-link-pattern` (or `@allure.link(...)`), mark critical paths via `@allure.severity(...)`, attach JSON via `allure.attach(..., attachment_type=allure.attachment_type.JSON)`, and mask sensitive params (`mode=allure.parameter_mode.MASKED` or `HIDDEN`).
1. **Implement red -> green & audit**: drop `@pytest.mark.wip`, implement `src/`, wire `test:acceptance` into `tasks.all` once a non-`@wip` spec exists (`pytest` exits `5` on empty selection), and run the [test-weakening diff audit](../GUIDE.md#workflow).

## Setup, Zero-Node Markdown, & Opt-In Allure 3 HTML

- **Install & config**: run `UV_MALWARE_CHECK=1 uv add --preview-features malware-check --dev 'allure-pytest>=2.16.2'`, register `wip`/`sla` markers (`strict = true`, `filterwarnings = ["error"]`), add `[[tool.ty.overrides]]` for `tests/acceptance/**` (`rules.dynamic-function-decorator-return = "ignore"`), and copy [report_acceptance.py](../templates/report_acceptance.py) to `tests/acceptance/`.
- **Zero-Node Markdown (default)**: `report_acceptance.py` runs `pytest --allure-no-capture`, strips `host` labels, scrubs `MASKED`/`HIDDEN` params and repo/`HOME` paths in metadata/text/JSON attachments, scans `.cache/allure-results` via `betterleaks`, writes `.cache/acceptance-spec.md` (with links and non-normal severity), and fails on non-`@wip` failures (`--draft` permits all-`@wip`, and `--output <path>` sets Markdown path).
- **Opt-in Allure 3 HTML (`--html`)**: copy [allurerc.yaml](../templates/allurerc.yaml) (`singleFile: true`, `hideLabels`, `categories`, CEL `qualityGate`) and pin `"npm:allure" = "<version>"` in repo `mise.toml` (never unpinned `mise x`). `--html` probes `allure --version`, builds `.cache/allure-report/index.html`, and prints `allure log`. Use `*-perf.json` for `metricMax`/`metricMaxDeltaPercent` gates. `allure agent` adds `--expect-tests`, `--forbid-label`, `--expect-steps`, and `--rerun-latest --rerun-preset failed`.
- **CI & Zensical (opt-in)**: append `.cache/acceptance-spec.md` to `$GITHUB_STEP_SUMMARY` on PRs. Upload `.cache/allure-report/index.html` or mount `site/acceptance/index.html` after `zensical build --clean --strict` ([mounted portals](../../../../docs/references/site/references/configuration.md#mounted-portals)). Never commit generated files in `docs/` or publish private data. Cache `historyPath: .cache/history.jsonl` on `main` for trends.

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
