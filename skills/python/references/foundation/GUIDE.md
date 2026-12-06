---
name: foundation
description: "Configure Python package layout, PyPI metadata, uv/Ruff/ty tooling, workspaces, and project scaffolding."
---

# Python Stack Standard

Shared Python packaging and `uv`/`ruff`/`ty` defaults. Keep existing conventions and route specialists to their guides.

## Defaults

- **Interpreter & layout**: `mise` owns Python/`.python-version` (`3.14` is the default for widest compatibility, while `3.15` is fully wheel-ready for greenfield apps and pure-Python packages, per [tool-versions](../../../mise/references/tool-versions.md#workstation-and-projects)). `uv` owns `.venv` and `uv.lock`. Use `src/<package>/` (`dependencies = []` initially), qualify min Python via `uv run --isolated --locked --python <min> pytest`, and qualify library lower bounds via `UV_LOCKED=0 uv run --isolated --resolution lowest-direct --no-dev --with pytest pytest -q`.
- **Stdlib-first stack & gates**: apply the [craft decision matrix](../craft/GUIDE.md#stdlib-first-decision-matrix) (`argparse`, `sqlite3`, `dataclasses`/`tomllib`, `httpx2`, `pydantic`/`msgspec`, `structlog`, `fastapi` + `granian`, `psycopg`, `polars`). Baseline gates include Ruff (`PT`, `SLF001`, `TID251` banning bare `Mock`/`MagicMock`), `ty`, `deptry`, `validate-pyproject`, and `pytest` (`pytest-cov`, `pytest-randomly`, `pytest-socket`, `pytest-timeout`, `filterwarnings = ["error"]`, and branch cov + `diff-cover` via `check:test-diff`, as wired in [pyproject.toml.template](templates/pyproject.toml.template)).
- **Docs, templates, & migrations**: opt into Zensical API docs (`mkdocstrings-python` + `api-autonav`, not `pdoc`). Configure Jinja with `autoescape=True` and `StrictUndefined`, and rehearse Alembic/Django migrations on a backup copy.

## Workflow

1. **Bootstrap**: follow [bootstrap](references/bootstrap.md) (`Lean / Solo` for small internal tools, or `Standard / Published` / `Complex / Team` for shared or published repos). Django and `agents-cli` keep native layouts.
1. **Verify before delivery**: run focused tests, full gates, and a fresh-venv wheel install + import/CLI smoke check outside the repo. Finish with [library-maintenance](../craft/references/library-maintenance.md) and [PyPI publishing](references/pypi.md) when releasing.

## Tooling & Gotchas

### uv

- **Add, sync, & lock**: run `UV_MALWARE_CHECK=1 uv add --preview-features malware-check <pkg>` and `UV_MALWARE_CHECK=1 uv sync --locked --preview-features malware-check` (never export `UV_MALWARE_CHECK` globally). Check `uv lock --check`, commit `uv.lock`, and enforce `--locked` + pinned CI tools (`UV_LOCKED: "1"`, no bare `uvx`) per [ci-cd](../../../github/references/ci-cd/GUIDE.md#principles).
- **Hardening, audit, workspaces, & gates**: see [hardening](references/hardening.md) for wheel-only `no-build`, `exclude-newer` cooldowns, `[tool.uv.audit] ignore-until-fixed`, workspaces, internal registries, and opt-in `tach` / `import-linter` / `ast-grep`.

### Ruff

- **Import order & Markdown**: run `uv run ruff check --select I --fix <paths>` before `ruff format`. Keep `extend-exclude = ["*.md"]` so `dprint` owns Markdown fences.
- **Suppressions & dead code**: require `# noqa: CODE` (`PGH004`/`RUF100`). Run ad-hoc dead-code probes via `UV_MALWARE_CHECK=1 uvx --preview-features malware-check 'vulture==2.16' src tests --min-confidence 60 --exclude '*/.venv/*' --ignore-decorators '@*_validator,@*.command,@*.callback'` and verify hits with `rg`.

### ty

- **Bounds, precedence, & suppressions**: pin `ty>=1.1.0`. Note that `ty.toml` overrides `[tool.ty]` and `[tool.ty.environment].python-version` overrides `requires-python`. Require `# ty: ignore[rule]` with `blanket-ignore-comment = "error"` and `unused-ignore-comment = "error"`, and never pass `--exit-zero-on-warning` or `--add-ignore`.
- **Legacy baseline (`0.0.93+`)**: `[tool.ty] baseline = "ty-baseline.json"`, update once (`ty check --update-baseline`), and accept only entry-deleting diffs.

## Documentation

- Upstream: [astral-sh/claude-code-plugins](https://github.com/astral-sh/claude-code-plugins) ([vendor-skills](../../../agent-harnesses/references/vendor-skills.md)) · [Python](https://docs.python.org/3/) · [uv](https://docs.astral.sh/uv/) ([releases](https://github.com/astral-sh/uv/releases)) · [Ruff](https://docs.astral.sh/ruff/) ([releases](https://github.com/astral-sh/ruff/releases)) · [ty](https://docs.astral.sh/ty/) ([releases](https://github.com/astral-sh/ty/releases)) · [hardening](references/hardening.md) · Companions: [craft](../craft/GUIDE.md), [language](../language.md), [testing](../testing/GUIDE.md).
