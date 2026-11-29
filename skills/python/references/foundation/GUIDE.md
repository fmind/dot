---
name: foundation
description: "Configure Python package layout, PyPI metadata, uv/Ruff/ty tooling, workspaces, and project scaffolding."
---

# Python Stack Standard

Shared Python packaging and `uv`/`ruff`/`ty` defaults; keep existing conventions and route specialists to their guides.

## Defaults

- **Interpreter & layout**: `mise` owns Python/`.python-version` (`3.14` default for widest compatibility; `3.15` is fully wheel-ready for greenfield apps and pure-Python packages; [tool-versions](../../../mise/references/tool-versions.md#workstation-and-projects)). `uv` owns `.venv` and `uv.lock`. Use `src/<package>/` (`dependencies = []` initially); qualify min Python via `uv run --isolated --locked --python <min> pytest` and library lower bounds via `UV_LOCKED=0 uv run --isolated --resolution lowest-direct --no-dev --with pytest pytest -q`.
- **Stdlib-first stack & gates**: apply the [craft decision matrix](../craft/GUIDE.md#stdlib-first-decision-matrix) (`argparse`, `sqlite3`, `dataclasses`/`tomllib`, `httpx2`, `pydantic`/`msgspec`, `structlog`, `fastapi` + `granian`, `psycopg`, `polars`). Baseline gates: Ruff, `ty`, `deptry`, `validate-pyproject`, `pytest` (`pytest-cov`, `pytest-randomly`, `pytest-socket`, `pytest-timeout`, `filterwarnings = ["error"]`, branch cov + `diff-cover`; [pyproject.toml.template](templates/pyproject.toml.template)).
- **Docs, templates, & migrations**: opt-in Zensical API docs (`mkdocstrings-python` + `api-autonav`, not `pdoc`); Jinja `autoescape=True` + `StrictUndefined`; rehearse Alembic/Django migrations on a backup copy.

## Workflow

1. **Bootstrap**: follow [bootstrap](references/bootstrap.md) (`Lean / Solo` for small internal tools; `Standard / Published` or `Complex / Team` for shared or published repos). Django and `agents-cli` keep native layouts.
1. **Verify before delivery**: run focused tests, full gates, and a fresh-venv wheel install + import/CLI smoke check outside the repo; finish with [library-maintenance](../craft/references/library-maintenance.md) and [PyPI publishing](references/pypi.md) when releasing.

## Tooling & Gotchas

### uv

- **Add, sync, & lock**: run `UV_MALWARE_CHECK=1 uv add --preview-features malware-check <pkg>` and `UV_MALWARE_CHECK=1 uv sync --locked --preview-features malware-check` (never export `UV_MALWARE_CHECK` globally). Check `uv lock --check`, commit `uv.lock`, and enforce `--locked` + pinned CI tools (`UV_LOCKED: "1"`, no bare `uvx`) per [ci-cd](../../../github/references/ci-cd/GUIDE.md#principles).
- **Hardening, audit, workspaces, & gates**: see [hardening](references/hardening.md) for wheel-only `no-build`, `exclude-newer` cooldowns, `[tool.uv.audit] ignore-until-fixed`, workspaces, internal registries, and opt-in `tach` / `import-linter` / `ast-grep`.

### Ruff

- **Import order & Markdown**: run `uv run ruff check --select I --fix <paths>` before `ruff format`; keep `extend-exclude = ["*.md"]` so `dprint` owns Markdown fences.
- **Suppressions & dead code**: require `# noqa: CODE` (`PGH004`/`RUF100`); run ad-hoc dead-code probes via `UV_MALWARE_CHECK=1 uvx --preview-features malware-check 'vulture==2.16' src tests --min-confidence 60 --exclude '*/.venv/*' --ignore-decorators '@*_validator,@*.command,@*.callback'` and verify hits with `rg`.

### ty

- **Bounds, precedence, & suppressions**: pin `ty>=<latest>,<0.1`; `ty.toml` overrides `[tool.ty]` and `[tool.ty.environment].python-version` overrides `requires-python`. Require `# ty: ignore[rule]` (`blanket-ignore-comment = "error"`, `unused-ignore-comment = "error"`; never `--exit-zero-on-warning` or `--add-ignore`).
- **Legacy baseline (`0.0.93+`)**: `[tool.ty] baseline = "ty-baseline.json"`, update once (`ty check --update-baseline`), and accept only entry-deleting diffs.

## Documentation

- Upstream: [astral-sh/claude-code-plugins](https://github.com/astral-sh/claude-code-plugins) ([vendor-skills](../../../agent-harnesses/references/vendor-skills.md)) · [Python](https://docs.python.org/3/) · [uv](https://docs.astral.sh/uv/) ([releases](https://github.com/astral-sh/uv/releases)) · [Ruff](https://docs.astral.sh/ruff/) ([releases](https://github.com/astral-sh/ruff/releases)) · [ty](https://docs.astral.sh/ty/) ([releases](https://github.com/astral-sh/ty/releases)) · [hardening](references/hardening.md) · Companions: [craft](../craft/GUIDE.md), [language](../language.md), [testing](../testing/GUIDE.md).
