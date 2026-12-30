---
name: foundation
description: "Configure Python layout, uv/Ruff/ty tooling, supply-chain hardening, workspaces, and bootstrap."
---

# Python Stack Standard

Shared packaging, supply-chain hardening, `uv`/`Ruff`/`ty` tooling, workspaces, and library hygiene defaults.

## Defaults

- **Python pin**: Default to the latest stable Python minor in `mise.toml` and `.python-version` (honoring a customer's pinned runtime on client projects).
- **Layout**: Copy [pyproject.toml.template](../../templates/pyproject.toml.template) via [bootstrap](bootstrap.md), checking the [tool-choice matrix](../craft.md#stdlib-first-decision-matrix) before adding deps.
- **Verify built wheels**: Export `UV_NO_EDITABLE: "1"` in CI workflow `env:` so `uv sync` and `uv run` test the built wheel.

## Tooling, Hardening & Workspaces

### uv

- **Security flags**: Pass `UV_MALWARE_CHECK=1` on install/add/upgrade commands (never globally), and commit `uv.lock` with `UV_LOCKED: "1"` in CI.
- **Cooldown and wheels**: Keep `exclude-newer = "2d"`, `no-build = true`, and preview audit/malware opt-ins in `[tool.uv]` per [pyproject.toml.template](../../templates/pyproject.toml.template).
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

## Library Maintenance Deltas

Shared zero-side-effect and SemVer rules live in [engineering/craft](../../../engineering/references/craft.md#library-maintenance).

- **Surface**: Declare `__all__`, ship empty `src/<package>/py.typed`, and never call `httpx2.alias_httpx()` on import.
- **Library logging**: Attach `logging.NullHandler()` to `logging.getLogger(__name__)`.
- **Runtime deps**: Declare lower-bound runtime deps (`"<pkg>>=<min>"`, no upper major caps except pre-1.0).
- **Errors & deprecations**: Expose one base `MyLibError(Exception)` and emit `DeprecationWarning` with `stacklevel=2`.
- **Wheel check**: Check `uv build --clear --no-sources` zips (`python3 -m zipfile -l dist/*.whl`) to verify `py.typed` is included and tests are absent.
- **PyPI publishing**: Publish public packages via OIDC Trusted Publishing (`pypa/gh-action-pypi-publish`).

## References

- [bootstrap](bootstrap.md): Step-by-step Python repository scaffolding (both `mise` and plain-`uv` customer repos).
