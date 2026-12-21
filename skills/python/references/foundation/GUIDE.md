---
name: foundation
description: "Configure Python package layout, PyPI metadata, uv/Ruff/ty tooling, workspaces, and project scaffolding."
---

# Python Stack Standard

Shared Python packaging and `uv`, Ruff, and `ty` defaults.

Preserve existing conventions and route specialists to their dedicated guides.

## Defaults

### Runtime and layout

- **Interpreter and version sync**: Pin project Python in `mise.toml` (`3.15` default for greenfield apps, CLIs, services, and scripts; `3.14` only for public PyPI libraries needing `n - 1` consumers, per [tool-versions](../../../mise/references/tool-versions.md#workstation-and-projects)) and keep `.python-version` aligned so bare `uv` matches the same patch.
- **Package floor tests**: Let `uv` own `.venv`, `uv.lock`, and `src/<package>/` (`dependencies = []` initially), testing minimum Python and lowest-direct bounds cleanly on reusable libraries.

```bash
# reusable library min-Python and lowest-direct checks:
uv run --isolated --locked --python <min> pytest
UV_LOCKED=0 UV_MALWARE_CHECK=1 uv run --isolated --no-build --preview-features malware-check --resolution lowest-direct --no-dev --with pytest pytest -c /dev/null --ignore=tests/claims -q
```

### Stack, docs, and migrations

- **Stdlib-first stack and gates**: Apply the [craft library floor and decision matrix](../craft/references/library-floor.md#stdlib-first-decision-matrix) and start from [pyproject.toml.template](templates/pyproject.toml.template) for canonical Ruff, ty, and pytest settings, keeping `deptry` and `pytest-cov` opt-in for larger packages.
- **Docs, templates, and migrations**: Opt into Zensical API docs (`mkdocstrings-python` plus `api-autonav`, not `pdoc`), configure Jinja with `autoescape=True` and `StrictUndefined`, and rehearse Alembic or Django migrations on a backup copy.

## Workflow

### 1. Bootstrap the project tier

- Follow [bootstrap](references/bootstrap.md) (`Lean / Solo` for small internal tools, `Standard / Published` or `Complex / Team` for shared repos).
- Preserve native layouts on Django and `agents-cli` projects.

### 2. Verify before delivery

- Run focused tests and full gates locally, and export `UV_NO_EDITABLE: "1"` in CI (not just `uv sync --no-editable`, because `uv run` re-syncs to editable otherwise) so the full test suite exercises the real built wheel (package data and entry points) without a separate `cd.yml` wheel smoke script.
- Finish with [library-maintenance](../craft/references/library-maintenance.md) and [PyPI publishing](references/pypi.md) when releasing.

## Tooling & Gotchas

### uv

- **Malware-checked installs**: Run `UV_MALWARE_CHECK=1 uv add <pkg>` and `UV_MALWARE_CHECK=1 uv sync --locked` (pass `--preview-features malware-check` only when `[tool.uv] preview-features` is absent), never exporting `UV_MALWARE_CHECK` globally.
- **Lock enforcement**: Commit `uv.lock`, check `uv lock --check`, and enforce `UV_LOCKED: "1"` in CI ([ci-cd](../../../github/references/ci-cd/GUIDE.md#principles)).
- **Hardening, audit, workspaces, and gates**: See [hardening](references/hardening.md) for wheel-only `no-build`, `exclude-newer` cooldowns, `[tool.uv.audit] ignore-until-fixed`, workspaces, internal registries, and opt-in `tach`, `import-linter`, and `ast-grep`.

### Ruff

- **Curated defaults and concise output**: Use `extend-select` on top of Ruff `0.17+`'s curated default rules with `output-format = "concise"`, Ruff's default McCabe complexity ceiling (`10` on `src/`), and inline `# why` comments on every `ignore` and `per-file-ignores` entry ([pyproject.toml.template](templates/pyproject.toml.template)).
- **Safe fixes and Markdown**: Run `uv run --locked ruff check --select=I --fix-only <paths>` before `ruff format`, keeping `extend-exclude = ["*.md"]` so dprint owns Markdown fences.
- **Suppressions**: Require explicit `# noqa: CODE` or `# ruff: ignore[CODE]` (`PGH` rejects blanket ignores and uncalled mock asserts, and `RUF100`/`RUF102` flag unused or invalid codes).
- **Dead-code probes**: Run Vulture and verify every hit with ripgrep.

```bash
UV_MALWARE_CHECK=1 uvx --preview-features malware-check 'vulture==2.16' src tests --min-confidence 60 --exclude '*/.venv/*' --ignore-decorators '@*_validator,@*.command,@*.callback'
```

### ty

- **Bounds and precedence**: Keep `[tool.ty]` per-project with `[tool.ty.terminal] output-format = "concise"` (avoiding `~/.config/ty/ty.toml`, which merges into project configs), noting `ty.toml` overrides `[tool.ty]` and `[tool.ty.environment].python-version` overrides `requires-python`.
- **Strict rules and suppressions**: Set `respect-type-ignore-comments = false` and `[tool.ty.rules] all = "error"`, ignoring only the noisy gradual-typing rules (`redundant-condition-strict`, `truthiness-test-of-none-union`, `unsound-assignment`, `unsound-return`, `unsound-yield`) so only explicit `# ty: ignore[rule]` comments apply.
- **No warning bypasses**: Never pass `--exit-zero-on-warning` or `--add-ignore`, since `ty 1.x` fails on warnings by default.
- **Legacy baseline**: Set `[tool.ty] baseline = "ty-baseline.json"`, update once (`ty check --update-baseline`), and accept only entry-deleting diffs.

## Documentation

- [Python docs](https://docs.python.org/3/)
- [uv docs](https://docs.astral.sh/uv/) ([releases](https://github.com/astral-sh/uv/releases))
- [Ruff docs](https://docs.astral.sh/ruff/) ([releases](https://github.com/astral-sh/ruff/releases))
- [ty docs](https://docs.astral.sh/ty/) ([releases](https://github.com/astral-sh/ty/releases))
- [Hardening reference](references/hardening.md)
- Upstream plugins: [astral-sh/agent-plugins](https://github.com/astral-sh/agent-plugins) ([vendor-skills](../../../agent-harnesses/references/vendor-skills.md))
- Companion skills: [craft](../craft/GUIDE.md), [language](../language.md), [testing](../testing/GUIDE.md).
