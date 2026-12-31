---
name: foundation
description: "Configure Python layout, uv/Ruff/ty tooling, supply-chain hardening, workspaces, and bootstrap."
---

# Python Stack Standard & Bootstrap

Shared packaging, supply-chain hardening, uv, Ruff, and ty tooling, workspaces, library hygiene, and project bootstrap.

[github/bootstrap](../../github/references/bootstrap.md) owns repository tiers, licenses, and shared repo files.

## Defaults

- **Python pin**: Default to the latest stable Python minor in `mise.toml` and `.python-version` (honoring a customer's pinned runtime on client projects).
- **Layout**: Copy [pyproject.toml.template](../templates/pyproject.toml.template) via [Bootstrap](#bootstrap), checking the [tool-choice matrix](craft.md#stdlib-first-decision-matrix) before adding deps.
- **Verify built wheels**: Export `UV_NO_EDITABLE: "1"` in CI workflow `env:` so `uv sync` and `uv run` test the built wheel.

## Tooling, hardening & workspaces

### uv

- **Security flags**: Pass `UV_MALWARE_CHECK=1` on install/add/upgrade commands (never globally), and commit `uv.lock` with `UV_LOCKED: "1"` in CI.
- **Cooldown and wheels**: Keep `exclude-newer = "2d"`, `no-build = true`, and preview audit/malware opt-ins in `[tool.uv]` per [pyproject.toml.template](../templates/pyproject.toml.template).
- **Wheel & CVE overrides**: Use `no-binary-package` only for sdist-only deps and `exclude-newer-package = { "<pkg>" = false }` for urgent CVEs.
- **Env hygiene**: Inspect `.venv/` with `uv pip show`, and unset `UV_PROJECT` on sibling repos instead of `--no-config`.
- **Audit triage**: Triage `uv audit` via upgrades or `[tool.uv.audit] ignore-until-fixed`.
- **Workspaces**: Share one root `uv.lock` with `workspace = true`, targeting checks with `--package <member>`.
- **Private registries**: Set `keyring-provider = "subprocess"` on private `[[tool.uv.index]]`.

```bash
UV_MALWARE_CHECK=1 uv add <pkg>
UV_MALWARE_CHECK=1 uv sync --all-groups --locked
uv lock --upgrade-package <pkg>
```

### Ruff and ty

- **Ruff**: Keep `# noqa: CODE` explicit with a `# why` comment on any ignore.
- **ty config**: Keep `[tool.ty]` inside `pyproject.toml` (note a standalone `ty.toml` overrides it).
- **ty strictness**: Never pass `--exit-zero-on-warning` or `--add-ignore`, and require explicit `ty: ignore[<rule>]` instead of bare `# type: ignore`.

## Library maintenance deltas

Shared zero-side-effect and SemVer rules live in [engineering/craft](../../engineering/references/craft.md#library-maintenance).

- **Surface**: Ship empty `src/<package>/py.typed` and never call `httpx2.alias_httpx()` on import (`__all__` and `NullHandler` per [craft](craft.md)).
- **Runtime deps**: Declare lower-bound runtime deps (`"<pkg>>=<min>"`, no upper major caps except pre-1.0).
- **Errors & deprecations**: Expose one base `MyLibError(Exception)` and emit `DeprecationWarning` with `stacklevel=2`.
- **Wheel check**: Check `uv build --clear --no-sources` zips (`python3 -m zipfile -l dist/*.whl`) to verify `py.typed` is included and tests are absent.
- **PyPI publishing**: Publish public packages via OIDC Trusted Publishing (`pypa/gh-action-pypi-publish`).

## Bootstrap

Skip `uv init` to avoid overwrites.

On plain-`uv` repos without `mise`, copy `pyproject.toml`, `README.md`, `LICENSE`, `.gitignore`, `.python-version`, and `src/<package>/__init__.py` (omitting `readme`/`license-files` if absent), then run `uv sync`, `ruff`, `ty`, and `pytest`.

### 1. Create layout and Python starter files

```bash
mkdir -p <slug>/src/<package> <slug>/tests
touch <slug>/src/<package>/py.typed
python3 -c 'import sys; print(f"{sys.version_info.major}.{sys.version_info.minor}")' > <slug>/.python-version
cd <slug>
```

- Copy [pyproject.toml.template](../templates/pyproject.toml.template) -> `pyproject.toml` and [gitignore](../templates/gitignore) -> `.gitignore`.
- Set `license = "LicenseRef-Proprietary"` privately or `MIT` publicly ([github/bootstrap](../../github/references/bootstrap.md#licenses)).
- On Standard `mise` repos, add shared tier files per [github/bootstrap](../../github/references/bootstrap.md), using [ci-python.yml](../../github/templates/workflows/ci-python.yml), swapping `gomod` to `uv` in `dependabot.yml`, and adding the [Python lefthook delta](../../git-delivery/references/lefthook.md#stack-formatter-deltas).
- Layer the Python delta below onto [repo-core.toml](../../mise/templates/repo-core.toml), adding `ruff check`, `ruff format --check`, `ty check`, and `uv lock --check` to `check`, `ruff` format steps to `format`, and `depends = ["vuln"]` on `secure`:

```toml
[vars]
uv = "uv run --locked"

[tools]
python = "latest"
uv = "latest"

[tasks.all]
depends = ["check", "test"]
run = [{ task = "build" }]

[tasks.build]
run = "uv build --clear --no-sources"

[tasks.install]
env = { UV_MALWARE_CHECK = "1" }
run = ["uv sync --all-groups --locked", "lefthook install"]

[tasks.secure]
depends = ["vuln"]

[tasks.test]
env.TZ = "UTC"
run = "{{vars.uv}} pytest"

[tasks.vuln]
run = "uv audit --locked"
```

### 2. Lock and validate

```bash
git init -b main
uv lock
# Standard mise repos (uncomment [tool_config] locked = true after locking):
mise trust -y && mise lock && mise install
dprint config add --checksum --minimum-dependency-age P2D npm:dprint-plugin-yaml npm:@dprint/json npm:@dprint/markdown npm:@dprint/toml
arbitre update --apply
mise run install && mise run all
```
