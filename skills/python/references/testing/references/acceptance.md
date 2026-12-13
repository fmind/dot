# Black-Box Acceptance Specs (`pytest-claims`)

Use `tests/claims/` as the black-box acceptance layer on Python apps, CLIs, APIs, and agents (keep flat `tests/` on tiny utilities). `pytest-claims` turns `@claim`-decorated pytest tests into deterministic, Git-committed Markdown (`claims/README.md`, `claims/<slug>.md`) and JSON (`claims/json/*.json`) living specifications with zero extra runtime dependencies beyond `pytest>=9.0`.

## Two-Layer Layout

- **Design docs**: `README.md` owns setup, while [spec-prd](../../../../docs/references/spec-prd.md) and [adr-rfc](../../../../docs/references/adr-rfc.md) own non-goals and decisions. Never duplicate hand-written Markdown scenario trees or `.feature` files.
- **Unit & contract tests (`tests/test_<module>.py`)**: keep fast unit, boundary, error-path, and property tests in plain `pytest` (select only non-claim tests via `pytest -m "not claims"`).
- **Black-box claim specs (`tests/claims/`)**: exercise only public boundaries (CLI subprocess, loopback server, `TestClient`, public API) against temp stores. Avoid duplicating unit option matrices, and optionally block internal `monkeypatch` via [conftest.py](../templates/conftest.py).

## Authoring Clear, Deterministic Specs

1. **Structure capabilities via PEP 257 docstrings**: put the module title and description in the module docstring, section headings in `class Test...:` docstrings, and claim titles and summaries in `@claim` test docstrings.
1. **Use mnemonic stable IDs and tags**: prefer explicit IDs like `@claim(id="CLI-WHOAMI", tags=("cli",))` so PRs and issues cite them reliably across refactors (`tags` accepts `tuple[str, ...]` or `list[str]`).
1. **Track planned work spec-first**: commit failing specs with `@claim(status="todo", reason="...")` (strict expected failure that turns red the instant assertions pass) or per-parameter `pytest.param(..., marks=claim(status="todo", reason="..."))`.
1. **Record concise steps and facts**: use `with step("..."):` for multi-phase journeys and `record("...", key=value)` for deterministic boundary facts; wrap sensitive inputs with `masked(value)` (workers also auto-redact sensitive keys and scrub local paths and hostile Unicode eagerly).
1. **Keep diffs line-stable and cross-platform**: source links omit volatile `#L<line>` anchors by default (enable `claims_source_lines = true` in `[tool.pytest]` only when needed). Add `* text=auto eol=lf` in `.gitattributes` so Windows checkouts stay clean under `--claims-check`.
1. **Nested configs and monorepos**: when running pytest with `-c subdir/pyproject.toml`, pass `--rootdir=.` to write root-level `claims/`, or keep `claims/` inside the package directory.

## Setup, Preview, & CI Delivery

- **Dependencies & typing**: run `UV_MALWARE_CHECK=1 uv add --group dev --preview-features malware-check pytest-claims`. `pytest-claims` ships strict PEP 561 types (`py.typed`) and works under `ty`, `mypy --strict`, and `basedpyright` with zero `[[tool.ty.overrides]]`.
- **Local authoring**: run `pytest tests/claims/<file>.py --claims-preview` to print rendered Markdown to stdout without touching disk, or `mise run claims` to regenerate committed `claims/` and prune stale modules.
- **CI drift gate**: run `mise run check:claims` (`pytest --claims-check`, or `pytest -m "not integration" --claims-check` when skipping non-claim integration tests) inside `mise run all` to verify zero drift without modifying disk.
- **JSON Schema validation**: validate `claims/json/*.json` offline against the packaged Draft 2020-12 schema via `pytest_claims.schema_path()`.

```toml
# mise.toml (claims overlay; wire check:claims into tasks.all once tests/claims/ exists)
[tasks.all]
alias = "a"
description = "Run unified tests with read-only claims check, static checks, and build"
run = [{ task = "check:claims" }, { task = "check" }, { task = "build" }]

[tasks.test]
alias = "t"
description = "Run offline unit and claim tests without writing claims/"
env.TZ = "UTC"
run = 'uv run --locked pytest -m "not integration and not e2e"'

[tasks."check:claims"]
description = "Run offline tests and verify claims/ matches without writing"
env.TZ = "UTC"
run = 'uv run --locked pytest -m "not integration and not e2e" --claims-check'

[tasks.claims]
description = "Run claim specs and regenerate claims/"
env.TZ = "UTC"
run = 'uv run --locked pytest tests/claims -m "not integration and not e2e" --claims'
```

Sources: [pytest-claims](https://github.com/fmind/pytest-claims) · [pytest parametrization](https://docs.pytest.org/en/stable/how-to/parametrize.html).
