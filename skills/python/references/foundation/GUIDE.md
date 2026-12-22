---
name: foundation
description: "Configure Python package layout, PyPI metadata, uv/Ruff/ty tooling, workspaces, and project scaffolding."
---

# Python Stack Standard

Shared packaging defaults for uv, Ruff, and ty.

Preserve existing conventions and route specialists to dedicated guides.

## Defaults

### Runtime and layout

- **Python pin**: Pin the current Python minor from `mise.toml` for greenfield apps, CLIs, services, and scripts.
- **Library floor**: Pin `n - 1` only for public PyPI libraries needing broader consumers per [tool-versions](../../../mise/references/tool-versions.md#workstation-and-projects).
- **Exact patch**: Match `.python-version` to `mise.toml` so bare `uv` resolves the same patch.
- **Layout**: Let uv own `.venv`, `uv.lock`, and `src/<package>/` with `dependencies = []` initially.
- **Floor tests**: Run min-Python and `lowest-direct` checks per [library-maintenance](../craft/references/library-maintenance.md#compatibility--release-verification).

### Stack, docs, and migrations

- **Stdlib first**: Apply the [library floor matrix](../craft/references/library-floor.md#stdlib-first-decision-matrix) before adding dependencies.
- **Tool config**: Copy [pyproject.toml.template](templates/pyproject.toml.template), keeping `deptry` and `pytest-cov` opt-in.
- **Docs and templates**: Opt into Zensical with `mkdocstrings-python` and `api-autonav` (not `pdoc`), and enable Jinja `autoescape=True` and `StrictUndefined`.
- **Migrations**: Rehearse Alembic or Django migrations on a backup copy first.

## Workflow

### 1. Bootstrap the project tier

- Follow [bootstrap](references/bootstrap.md) to pick `Lean / Solo` or `Standard / Published`.
- Preserve native layouts on Django and `agents-cli` projects.

### 2. Verify before delivery

- Export `UV_NO_EDITABLE: "1"` in CI so `uv run` tests the built wheel instead of re-syncing editable.
- Finish library releases with [library-maintenance](../craft/references/library-maintenance.md).

## Tooling & Gotchas

### uv

- **Malware checks**: Pass `UV_MALWARE_CHECK=1` per command (never export globally), adding `--preview-features malware-check` only when `[tool.uv] preview-features` is absent.
- **Audit preview flag**: Pass `--preview-features audit-command` (or `audit-command,json-output` for JSON) on `uv audit` only when `[tool.uv] preview-features` is absent.
- **Locking**: Commit `uv.lock` and enforce `UV_LOCKED: "1"` in CI per [ci-cd](../../../github/references/ci-cd/GUIDE.md#principles).
- **Hardening**: See [hardening](references/hardening.md) for `no-build`, `exclude-newer`, `uv audit`, workspaces, registries, and structural gates.

```bash
UV_MALWARE_CHECK=1 uv add <pkg>
UV_MALWARE_CHECK=1 uv sync --locked
uv lock --check
```

### Ruff

- **Defaults**: Layer `extend-select` onto Ruff defaults with `output-format = "concise"`, McCabe ceiling `10` on `src/`, and `# why` comments on every ignore ([template](templates/pyproject.toml.template)).
- **Markdown**: Keep `extend-exclude = ["*.md"]` so dprint owns Markdown fences.
- **Suppressions**: Require `# noqa: CODE` or `# ruff: ignore[CODE]` (`PGH` rejects blanket ignores and uncalled mock asserts, `RUF100`/`RUF102` flag unused or invalid codes).
- **Dead code**: Verify every Vulture hit with ripgrep before deleting.

```bash
uv run --locked ruff check --select=I --fix-only <paths>
uv run --locked ruff format <paths>
# Dead-code probe:
UV_MALWARE_CHECK=1 uvx 'vulture==<version>' src tests --min-confidence 60 --exclude '*/.venv/*' --ignore-decorators '@*_validator,@*.command,@*.callback'
```

### ty

- **Local config**: Keep `[tool.ty]` per project with `output-format = "concise"`, avoiding `~/.config/ty/ty.toml`.
- **Precedence**: `ty.toml` overrides `[tool.ty]`, and `[tool.ty.environment].python-version` overrides `requires-python`.
- **Strict rules**: Set `respect-type-ignore-comments = false` and `all = "error"`, copying only the 3 ignored rules documented in [pyproject.toml.template](templates/pyproject.toml.template).
- **Warnings and baselines**: Never pass `--exit-zero-on-warning` or `--add-ignore` (ty fails on warnings), and keep `ty-baseline.json` entry-deleting only.

```bash
# Generate once for legacy repos only:
uv run --locked ty check --update-baseline
```

## Documentation

- [Python docs](https://docs.python.org/3/)
- [uv docs](https://docs.astral.sh/uv/)
- [uv releases](https://github.com/astral-sh/uv/releases)
- [Ruff docs](https://docs.astral.sh/ruff/)
- [Ruff releases](https://github.com/astral-sh/ruff/releases)
- [ty docs](https://docs.astral.sh/ty/)
- [ty releases](https://github.com/astral-sh/ty/releases)
- [Hardening](references/hardening.md)
- [astral-sh/agent-plugins](https://github.com/astral-sh/agent-plugins)
- [vendor-skills](../../../agent-harnesses/references/vendor-skills.md)
- [craft](../craft/GUIDE.md)
- [language](../language.md)
- [testing](../testing/GUIDE.md)
