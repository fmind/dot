# BDD & Stakeholder Acceptance Reports (Opt-In)

Opt in only when stakeholders review high-level acceptance criteria or need Allure progress reports—keep core starters free of BDD and Node dependencies.

## Layer Boundaries (Zero Duplication)

- **Stakeholder layer (`features/<cap>.feature`, high-level business language)**: write coarse, plain-English outcomes (`3`–`5` declarative steps per scenario, one `When`, third-person actors, `Rule:` → Allure `story`, `@wip` for upcoming scope, `@sla` for business budgets). Never put HTTP status codes, JSON schemas, DB details, or unit error matrices in `.feature` files.
- **Technical middleground (`openspec/specs/<cap>/spec.md`, opt-in)**: when paired with [openspec](../../../../openspec/SKILL.md), match capability slugs (`openspec/specs/<cap>/spec.md` ↔ `features/<cap>.feature`), keep technical `SHALL/MUST` contracts plus one concise technical scenario in OpenSpec, and link to `features/<cap>.feature` without copying business narratives or `Examples:` tables.
- **Low-level code (`tests/`, always-on)**: keep unit, boundary, error-path, and property tests in `tests/` outside `tests/bdd/`, and isolate unit `mise run test` from BDD (`--ignore=tests/bdd -p no:allure_pytest_bdd`).
- **Lighter alternative (no Gherkin)**: when you want Allure feature/story reports without stakeholder-edited `.feature` files, skip `pytest-bdd` and install only `allure-pytest` (`@allure.feature(...)` / `@allure.story(...)` on pytest acceptance tests)—zero Gherkin glue or `reformat-gherkin`.

## Gherkin v6 & Binding (`pytest-bdd`)

- **Config & hygiene**: set `bdd_features_base_dir = "features"` in `[tool.pytest]`, register markers (`wip`, `sla`, `smoke`, `e2e`, `integration`) under `strict = true` + `filterwarnings = ["error"]`, and add `features/README.md` listing allowed `@tags` and `@wip` flow. Scaffold missing steps with `uv run --locked pytest --generate-missing tests/bdd`; add `reformat-gherkin` (`dev`, [uv](../../foundation/GUIDE.md#uv)) for `check:bdd` (`reformat-gherkin --check features` + `pytest --collect-only -q tests/bdd`).
- **Binding & hooks ([bdd-conftest.py](../templates/bdd-conftest.py))**: install `UV_MALWARE_CHECK=1 uv add --preview-features malware-check --dev 'pytest-bdd>=9.0' 'allure-pytest-bdd>=2.16.2'` (never alongside `allure-pytest`). Bind specs in `tests/bdd/test_features.py` via `scenarios(".")`, keep thin step defs in `tests/bdd/` (if splitting step modules, wire `pytest_plugins` carefully without leaking BDD fixtures into unit tests), and copy [bdd-conftest.py](../templates/bdd-conftest.py) to `tests/bdd/conftest.py` for `Feature → Rule → Scenario` Allure nesting and `@wip` skips (`request.node.get_closest_marker("wip")`; `scenario.tags` omits inherited tags). Attach `@sla` JSON via `allure.attach(..., attachment_type=allure.attachment_type.JSON)`.

## Isolated Execution & Allure 3 Reports

- **Separate unit vs BDD tasks**: override `mise run test` to run unit/contract tests only (`--ignore=tests/bdd -p no:allure_pytest_bdd`), wire `mise run test:bdd` (`uv run --locked pytest -q -m "not integration and not e2e and not wip" tests/bdd`) into `tasks.all` (so `ci.yml` executes it automatically), and run `mise run report:bdd` (including `@wip`; pass `--force-enable-socket` only for `@e2e`/`@integration`) when compiling stakeholder HTML.
- **Sanitize, scan with `betterleaks`, & compile**: copy [allurerc.yaml](../templates/allurerc.yaml) and [report_bdd.py](../templates/report_bdd.py) (`tests/bdd/report_bdd.py`), and pin `"npm:allure" = "<version>"` in `mise.toml`. `report_bdd.py` runs pytest with `--allure-no-capture`, strips `host` labels and local repo/`HOME` paths, scans `.cache/allure-results` with `betterleaks` (reusing `.betterleaks.toml`—zero custom secret regexes), and compiles single-file HTML via `allure generate` so `qualityGate.rules` enforce zero non-`@wip` failures (`historyPath: .cache/history.jsonl` enables trend history on `main`).
- **Deliver safely**: upload `.cache/allure-report/index.html` as a workflow artifact or mount under `site/bdd/index.html` inside `build:docs` after `zensical build --clean --strict` ([mounted portals](../../../../docs/references/site/references/configuration.md#mounted-portals); never publish private test data to public Pages).

```toml
# mise.toml (opt-in overlay; pairs with allurerc.yaml, tests/bdd/conftest.py, tests/bdd/report_bdd.py)
[tools]
"npm:allure" = "<version>"

[tasks.all]
alias = "a"
description = "Check, test (unit + BDD), and build without rewriting source files"
run = ["mise run check", "mise run test", "mise run test:bdd", "mise run build"]

[tasks.test]
alias = "t"
description = "Run offline unit tests isolated from BDD with the coverage gate"
env.TZ = "UTC"
run = 'uv run --locked pytest -q --ignore=tests/bdd -p no:allure_pytest_bdd -m "not integration and not e2e" --cov --cov-report='

[tasks."test:bdd"]
description = "Run implemented offline BDD acceptance specs"
run = 'uv run --locked pytest -q -m "not integration and not e2e and not wip" tests/bdd'

[tasks."report:bdd"]
description = "Run BDD specs (including @wip), sanitize results, scan with betterleaks, and build Allure 3 HTML"
run = "uv run --locked python tests/bdd/report_bdd.py"
```

Sources: [pytest-bdd](https://pytest-bdd.readthedocs.io/en/latest/) · [Allure pytest-bdd](https://allurereport.org/docs/pytestbdd/) · [Allure pytest](https://allurereport.org/docs/pytest/) · [Allure 3](https://allurereport.org/docs/v3/) · [Gherkin Reference](https://cucumber.io/docs/gherkin/reference/) · [reformat-gherkin](https://github.com/ducminh-phan/reformat-gherkin).
