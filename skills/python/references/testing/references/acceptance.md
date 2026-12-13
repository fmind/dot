# Black-Box Acceptance Specs (`pytest-claims`)

Use `tests/claims/` by default as the black-box acceptance layer on Python apps, CLIs, APIs, and agents (keep flat `tests/` on tiny utilities). `pytest-claims` turns `@claim`-decorated pytest tests into deterministic, Git-committed Markdown (`claims/README.md`, `claims/<slug>.md`) and JSON (`claims/json/*.json`) living specifications with zero extra runtime dependencies beyond `pytest>=9.0`.

## Two-Layer Layout

- **Design docs**: `README.md` owns setup, [spec](../../../../spec/SKILL.md) owns the informal-spec to colleague-draft loop, and [spec-prd](../../../../docs/references/spec-prd.md) and [adr-rfc](../../../../docs/references/adr-rfc.md) own PRDs and decisions (keep global context such as system boundaries, data flow, non-goals, and cross-claim "why" decisions in a hand-written `claims/CONTEXT.md`, untouched by pruning). Never duplicate hand-written Markdown scenario trees or `.feature` files.
- **Unit & contract tests (`tests/test_<module>.py`)**: keep fast unit, boundary, error-path, and property tests in plain `pytest` (select only non-claim tests via `pytest -m "not claims"`).
- **Black-box claim specs (`tests/claims/`)**: exercise only public boundaries (CLI subprocess, loopback server, `TestClient`, public API) against temp stores. Avoid duplicating unit option matrices, and optionally block internal `monkeypatch` via [conftest.py](../templates/conftest.py).

## Authoring Clear, Deterministic Specs

1. **Structure capabilities via PEP 257 docstrings**: put the module title and description in the module docstring, section headings in `class Test...:` docstrings, and claim titles and summaries in `@claim` test docstrings.
1. **Use mnemonic stable IDs and tags**: prefer explicit IDs like `@claim(id="CLI-WHOAMI", tags=("cli",))` so PRs and issues cite them reliably across refactors (`tags` accepts `tuple[str, ...]` or `list[str]`).
1. **Pair happy-path and negative boundary claims**: match every promised behavior with at least one negative, abuse, or fail-closed claim (unauthorized denial, malformed input rejection, invalid transition blocked, redaction). Batch related negative cases via `@pytest.mark.parametrize` or pytest 9 `subtests` on warm in-process boundaries (`TestClient`, public API, temp stores) so suites stay fast, reserving cold subprocesses for CLI contract proofs.
1. **Drive public features via claim -> red -> code -> green -> refactor -> report**: write real public-boundary assertions under `@claim` (using `status="todo", reason="..."` and `--claims --claims-draft` for planned baselines, or `pytest.param(..., marks=claim(status="todo", reason="..."))`), prove assertion-level red (not an import or syntax error), and freeze `tests/claims/` before editing production code. Implement until green, remove `status="todo"`, refactor while staying green, regenerate `claims/` via `pytest tests/claims --claims`, and audit `git diff -- tests/claims/` before claiming green so frozen assertions stay intact and docstrings match actual assertions.
1. **Prove stateful invariants cleanly**: combine `@claim` with Hypothesis `@given(...)` (contract-only, zero iteration spam) or wrap `run_state_machine_as_test(MyMachine)` inside a `@claim` function with one deterministic `record(...)` summary outside `@rule` (never inside `@rule`), using tiered [Hypothesis profiles](property-tests.md#fast-hypothesis-profiles) to keep runs fast.
1. **Record concise steps and facts**: use `with step("..."):` for multi-phase journeys and `record("...", key=value)` for deterministic boundary facts; wrap sensitive inputs with `masked(value)` (workers also auto-redact sensitive keys and scrub local paths and hostile Unicode eagerly).
1. **Keep diffs stable across OSes and layouts**: source links omit volatile `#L<line>` anchors by default (opt in via `claims_source_lines = true`), `.gitattributes` needs `* text=auto eol=lf` on Windows, and nested `-c subdir/pyproject.toml` runs take `--rootdir=.` for root-level `claims/`.

## Setup, Preview, & CI Delivery

- **Dependencies & typing**: install with `UV_MALWARE_CHECK=1 uv add --group dev --preview-features malware-check pytest-claims`; ships `py.typed` and passes `ty`, `mypy --strict`, and `basedpyright` with zero overrides.
- **Local authoring**: use `pytest tests/claims/<file>.py --claims-preview` to print Markdown to stdout, or `mise run claims` to regenerate `claims/` and prune stale modules.
- **CI drift gate and formatter ownership**: wire `mise run check:claims` (`pytest --claims-check`) into `mise run all` to fail on drift without writing disk, and exclude `"claims/"` in `dprint.jsonc`.
- **JSON Schema validation**: validate `claims/json/*.json` offline via `pytest_claims.schema_path()`.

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
