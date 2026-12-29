---
name: foundation
description: "Configure Python package layout, uv/Ruff/ty tooling, supply-chain hardening, workspaces, and library releases."
---

# Python Stack Standard

Shared packaging, hardening, workspace, structural gate, and library maintenance defaults for uv, Ruff, and ty.

## Defaults

- **Python pin**: Match the current minor in `mise.toml` and `.python-version` (`n - 1` only for public PyPI libraries per [tool-versions](../../../mise/references/tool-versions.md#workstation-and-projects)).
- **Layout**: Copy [pyproject.toml.template](templates/pyproject.toml.template) (`dependencies = []`, opt-in `deptry`/`pytest-cov`) via [bootstrap](bootstrap.md).
- Check the [library floor](../craft.md#stdlib-first-decision-matrix) before adding deps.
- **Verify built wheels**: Export `UV_NO_EDITABLE: "1"` in CI workflow `env:` so `uv sync` and `uv run` test the built wheel.
- Rehearse Alembic or Django migrations on a backup copy first.

## Tooling, Hardening & Workspaces

### uv

- **Security flags**: Pass `UV_MALWARE_CHECK=1` per command (never globally), and commit `uv.lock` with `UV_LOCKED: "1"` in CI.
- Add `--preview-features malware-check` or `audit-command` only when absent from `[tool.uv]`.
- **Wheel-only and cooldown**: [pyproject.toml.template](templates/pyproject.toml.template) enables `no-build = true` and `exclude-newer = "2d"`.
- Use `no-binary-package = ["<pkg>"]` only for sdist-only deps and `exclude-newer-package = { "<pkg>" = false }` for urgent CVEs.
- **Audit and env hygiene**: Inspect `.venv/` with `uv pip show` and unset `UV_PROJECT` on sibling repos instead of `--no-config`.
- Triage `uv audit` via upgrades or dated `[tool.uv.audit] ignore-until-fixed = ["GHSA-..."]`.
- **Workspaces and registries**: Share one root `uv.lock` with `workspace = true`, targeting checks with `--package <member>` and ty per member.
- Use `keyring-provider = "subprocess"` on private `[[tool.uv.index]]`.

```bash
UV_MALWARE_CHECK=1 uv add <pkg>
UV_MALWARE_CHECK=1 uv sync --locked
uv lock --upgrade-package <pkg>
```

### Ruff and ty

- **Ruff deltas**: Keep `# noqa: CODE` explicit (`PGH`, `RUF100`/`RUF102`) and `# why` comments on ignores.
- Verify Vulture hits with `rg` before deleting.
- **ty deltas**: Keep `[tool.ty]` per project (a `ty.toml` overrides it), `respect-type-ignore-comments = false`, and `all = "error"`.
- Never pass `--exit-zero-on-warning` or `--add-ignore`, and keep `ty-baseline.json` entry-deleting only.

```bash
UV_MALWARE_CHECK=1 uvx 'vulture==<version>' src tests --min-confidence 60 --exclude '*/.venv/*' --ignore-decorators '@*_validator,@*.command,@*.callback'
```

## Structural Gates (Opt-In)

- **`import-linter` (default)**: Add dev `import-linter`, configure `[tool.importlinter]` (`layers`, `forbidden`, `acyclic_siblings`), and run `lint-imports --no-logo`.
- **`tach` (interface allowlists)**: Use `tach check --exact` and `tach show --mermaid -o -` offline, never `--web` which uploads remotely.
- **`ast-grep`**: Pin in `mise.toml` with `sgconfig.yml` (`severity: error`, `--custom-languages ignore`), running `ast-grep test` and `ast-grep scan` in `check`.

## Library Maintenance Deltas

Shared zero-side-effect, SemVer, and GitHub Releases rules live in [engineering/craft](../../../engineering/references/craft.md#library-maintenance).

- **Surface**: Declare `__all__`, ship empty `src/<package>/py.typed` (PEP 561), and attach `logging.NullHandler()` to `logging.getLogger(__name__)`.
- Never call `httpx2.alias_httpx()` at import time.
- **Deps and errors**: Declare lower-bound runtime deps only (`"<pkg>>=<min>"`, no upper major caps except pre-1.0) and keep extras in `[project.optional-dependencies]`.
- Expose one `MyLibError(Exception)` base and emit `warnings.warn(..., DeprecationWarning, stacklevel=2)` for deprecated kwargs.
- **Qualification**: Test `requires-python` floor and `lowest-direct` resolution.
- Inspect `uv build --clear --no-sources` wheel zips to verify `py.typed` is present and tests or caches are absent.
- **Metadata**: Set SPDX `license`, `license-files = ["LICENSE"]`, and email-less `authors`.
- **PyPI**: Publish via `pypa/gh-action-pypi-publish` ([ci-cd](../../../github/references/ci-cd/GUIDE.md), PEP 740) and yank broken releases with a reason (PEP 792).
- OIDC Trusted Publishing verifies `github.com/<owner>/<slug>`, `<owner>.github.io/<slug>/`, and **GitHub Statistics** only.

```bash
uv run --isolated --locked --python <min-version> pytest -q
pytest_ini=$(mktemp) && trap 'rm -f "$pytest_ini"' EXIT
UV_LOCKED=0 UV_MALWARE_CHECK=1 uv run --isolated --no-build --resolution lowest-direct --no-dev --with pytest pytest -c "$pytest_ini" --rootdir=. --ignore=tests/claims -q
uv build --clear --no-sources && python3 -m zipfile -l dist/*.whl
```
