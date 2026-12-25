# Black-Box Acceptance Specs (`pytest-claims`)

Use `tests/claims/` for black-box acceptance specs on apps, CLIs, APIs, and agents, emitting `claims/*.md` and `claims/json/*.json` with zero deps beyond `pytest`.

## Two-Layer Layout

### Documentation ownership

- **Design docs**: `README.md` owns setup, [spec](../../../../docs/references/spec/GUIDE.md) owns drafts, and [spec-prd](../../../../docs/references/spec-prd.md) plus [adr-rfc](../../../../docs/references/adr-rfc.md) own PRDs and decisions.
- **Global context**: Keep boundaries, data flow, non-goals, and cross-claim rationale in a hand-written `claims/CONTEXT.md` untouched by pruning.
- **No duplicates**: Skip hand-written Markdown scenario trees and `.feature` files.

### Test boundary split

- **Unit selection**: Keep fast unit, boundary, and property tests in `tests/test_<module>.py`, selecting them with `pytest -m "not claims"`.
- **Public-only claims**: Drive CLI, loopback, `TestClient`, or public APIs against temp stores. Set `claims_forbid_fixtures = ["monkeypatch"]` and shadow any root autouse `monkeypatch` in `tests/claims/conftest.py`.
- **Async claims**: Use `anyio_mode = "auto"` with a non-parametrized `anyio_backend` fixture returning `"asyncio"` so tables omit an `anyio_backend` column.

## Authoring Clear, Deterministic Specs

### 1. Structure IDs, docstrings, and negative cases

- **PEP 257**: Put module titles in module docstrings, headings in `class Test...:` docstrings, and claim titles in `@claim` docstrings.
- **IDs and tags**: Use mnemonic IDs like `@claim(id="CLI-WHOAMI", tags=("cli",))` where `tags` accepts `tuple[str, ...]` or `list[str]`.
- **Negative pairs**: Match every happy path with a fail-closed denial, invalid input, invalid transition, or redaction claim.
- **Warm batching**: Batch negative cases with `@pytest.mark.parametrize` or pytest `subtests` in-process, reserving cold subprocesses for CLI contracts.

### 2. Draft planned claims with `status="todo"`

- **Planned baselines**: Mark `@claim` or `pytest.param(..., marks=claim(status="todo", reason="..."))` and run `--claims --claims-draft`.
- **Promote on green**: Remove `status="todo"` after coding per [testing/GUIDE](../GUIDE.md) and [engineering/testing](../../../../engineering/references/testing.md), regenerate `claims/`, and verify docstrings match assertions in `git diff -- tests/claims/`.

### 3. Record facts, mask secrets, and embed properties

- **Steps and facts**: Use `with step("..."):` for journeys and `record("...", key=value)` for deterministic boundary facts.
- **Redaction**: Wrap sensitive inputs in `masked(value)`, alongside automatic key, local-path, and hostile-Unicode scrubbing.
- **Properties**: Combine `@claim` with `@given(...)` or `run_state_machine_as_test(MyMachine)` calling `record(...)` once outside `@rule`, using [Hypothesis profiles](property-tests.md#fast-hypothesis-profiles).

### 4. Keep claim diffs stable across OSes and layouts

- **Source links**: Omit `#L<line>` anchors by default unless `claims_source_lines = true` is set.
- **Cross-OS**: Set `* text=auto eol=lf` in `.gitattributes` on Windows, and pass `--rootdir=.` with `-c subdir/pyproject.toml`.

## Setup, Preview, & CI Delivery

- **Starters**: [pyproject.toml.template](../../foundation/templates/pyproject.toml.template), [mise.toml](../../foundation/templates/mise.toml), [dprint.jsonc](../../../../mise/templates/dprint.jsonc), and [gitattributes](../../foundation/templates/gitattributes) already wire `pytest-claims`, `claims_forbid_fixtures`, `mise run claims`, dprint ignore, and LF endings.
- **Enable check**: Once `@claim` specs exist, run `mise run claims` and append `--claims-check` to `mise run test`.
- **Typing and schema**: `pytest-claims` passes ty, `mypy --strict`, and `basedpyright` with zero overrides, and `pytest_claims.schema_path()` validates `claims/json/*.json` offline.

```bash
# Install in existing repos:
uv add --group dev pytest-claims
# Preview one file without writing:
uv run --locked pytest tests/claims/<file>.py --claims-preview
# Regenerate claims/ and prune stale modules:
mise run claims
```

## Documentation

- [pytest-claims](https://github.com/fmind/pytest-claims)
- [pytest parametrization](https://docs.pytest.org/en/stable/how-to/parametrize.html)
