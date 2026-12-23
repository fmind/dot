---
name: foundation
description: "Configure Python package layout, PyPI metadata, uv/Ruff/ty tooling, workspaces, and project scaffolding."
---

# Python Stack Standard

Shared packaging defaults for uv, Ruff, and ty.

## Defaults

- **Python pin**: Match the current minor in `mise.toml` and `.python-version` (`n - 1` only for public PyPI libraries per [tool-versions](../../../mise/references/tool-versions.md#workstation-and-projects)).
- **Layout**: Let uv own `.venv`, `uv.lock`, and `src/<package>/` (`dependencies = []` initially). Apply the [library floor matrix](../craft/references/library-floor.md#stdlib-first-decision-matrix) before adding deps.
- **Tool config**: Copy [pyproject.toml.template](templates/pyproject.toml.template) (`deptry` and `pytest-cov` opt-in), run floor tests per [library-maintenance](../craft/references/library-maintenance.md#compatibility--release-verification), and opt into Zensical with `mkdocstrings-python` and `api-autonav`.
- **Migrations**: Rehearse Alembic or Django migrations on a backup copy first.

## Workflow

1. **Bootstrap**: Follow [bootstrap](references/bootstrap.md) to pick `Lean / Solo` or `Standard / Published` (preserving Django and `agents-cli` layouts).
1. **Verify**: Export `UV_NO_EDITABLE: "1"` in CI so `uv run` tests the built wheel, and finish library releases with [library-maintenance](../craft/references/library-maintenance.md).

## Tooling & Gotchas

### uv

- **Security flags**: Pass `UV_MALWARE_CHECK=1` per command (never globally). Add `--preview-features malware-check` or `audit-command` only when absent from `[tool.uv]`.
- **Locking and hardening**: Commit `uv.lock` with `UV_LOCKED: "1"` in CI ([ci-cd](../../../github/references/ci-cd/GUIDE.md#principles)), and see [hardening](references/hardening.md) for `no-build`, `exclude-newer`, `uv audit`, and workspaces.

```bash
UV_MALWARE_CHECK=1 uv add <pkg>
UV_MALWARE_CHECK=1 uv sync --locked
uv lock --check
```

### Ruff

- **Defaults**: Layer `extend-select` with `output-format = "concise"`, McCabe `10` on `src/`, `extend-exclude = ["*.md"]`, and `# why` comments on ignores ([template](templates/pyproject.toml.template)).
- **Suppressions and dead code**: Require `# noqa: CODE` (`PGH`, `RUF100`/`RUF102` enforce it), and verify Vulture hits with `rg` before deleting.

```bash
uv run --locked ruff check --select=I --fix-only <paths>
uv run --locked ruff format <paths>
UV_MALWARE_CHECK=1 uvx 'vulture==<version>' src tests --min-confidence 60 --exclude '*/.venv/*' --ignore-decorators '@*_validator,@*.command,@*.callback'
```

### ty

- **Config**: Keep `[tool.ty]` per project (`output-format = "concise"`, no global `ty.toml`), `respect-type-ignore-comments = false`, and `all = "error"`. Note `ty.toml` overrides `[tool.ty]`.
- **Warnings and baselines**: Never pass `--exit-zero-on-warning` or `--add-ignore`, and keep `ty-baseline.json` entry-deleting only.

## Documentation

- [Python docs](https://docs.python.org/3/)
- [uv docs](https://docs.astral.sh/uv/)
- [Ruff docs](https://docs.astral.sh/ruff/)
- [ty docs](https://docs.astral.sh/ty/)
- [Hardening](references/hardening.md)
