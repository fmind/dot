# Python Hardening, Workspaces, & Structural Gates

Opt-in supply-chain hardening, workspace/registry layout, and mechanical architecture gates layered onto [foundation](../GUIDE.md).

## Supply-Chain Hardening & `uv audit`

- **Wheel-only builds (`no-build`)**: `[tool.uv] no-build = true` is already enabled by default in [pyproject.toml.template](../templates/pyproject.toml.template) to block sdist build-backend execution. Use `no-binary-package = ["<pkg>"]` sparingly as an exception only for sdist-only packages, since `no-binary-package` forces sdist builds on _all_ platforms (even where wheels exist).
- **Release cooldown (`exclude-newer`)**: default `[tool.uv] exclude-newer = "2d"` in [pyproject.toml.template](../templates/pyproject.toml.template) matches `mise.toml`'s `minimum_release_age = "2d"`.
  - Override per package via `exclude-newer-package = { "<pkg>" = false }` or an ISO date only for urgent CVE fixes, and pair with the malware-check rule for `uv add`/`uv sync` in [uv](../GUIDE.md#uv).
- **Inspect & verify**: inspect `.venv/` via `uv pip show`, unset `UV_*` (`UV_PROJECT`) on sibling repos instead of `--no-config`, and verify built wheels in CI with `UV_NO_EDITABLE: "1"` per [PyPI publishing](pypi.md).
- **Triage `uv audit`**: upgrade first (`uv lock --upgrade-package <pkg>`) or record `[tool.uv.audit] ignore-until-fixed = ["GHSA-..."]` (a list of string advisory IDs with dated TOML comments, never CLI `--ignore`).

## Workspaces & Internal Registries

- **Shared root lockfile**: share one root `uv.lock` across `[tool.uv.workspace]` members (`workspace = true` in `[tool.uv.sources]`, target individual packages with `--package <member>`, and run `ty` per member; add opt-in `deptry` when workspace dependency boundaries need mechanical enforcement).
- **Private registries**: declare internal indexes via `[[tool.uv.index]]` with `keyring-provider = "subprocess"`. Never place credentials or tokens in `pyproject.toml`.

## Architecture & Structural Gates (Opt-In)

Prefer mechanical rules over `AGENTS.md` prose once layers or recurring invariants grow:

- **Module boundaries (`import-linter` default, or `tach`)**:
  - **`import-linter` (default: 42M+ DL/mo, 3 deps, layered/forbidden contracts)**: add `--dev import-linter` and configure `[tool.importlinter]` (`root_package`) + `[[tool.importlinter.contracts]]` (`layers`/`forbidden`/`acyclic_siblings`).
    - Wire `uv run --locked lint-imports --no-logo` into `check` for deterministic architectural boundary checks.
  - **`tach` (opt-in Rust graph and explicit interfaces)**: add `--dev tach` (malware-checked `uv add`) only when per-module interface allowlists earn its extra footprint, initialize `tach.toml` (`tach init` / `tach sync`), and wire `uv run --locked tach check --exact` into `check` (`--output json` for agent parsing).
    - Inspect real imports offline via `uv run --locked tach show --mermaid -o -` (never `--web`, which uploads to a remote viewer).
- **Custom AST invariants (`ast-grep`)**: pin `ast-grep` in `mise.toml` (re-lock) and add `sgconfig.yml` (`ruleDirs: [.ast-grep/rules]`, `testDirs: [.ast-grep/tests]`) with `severity: error` rules and remediation `message:`.
  - Wire `ast-grep scan` into `check`, run `ast-grep test`, and keep `--custom-languages` at `ignore`.

Sources: [uv settings](https://docs.astral.sh/uv/reference/settings/) · [uv workspaces](https://docs.astral.sh/uv/concepts/projects/workspaces/) · [tach](https://docs.gauge.sh/) · [import-linter](https://import-linter.readthedocs.io/) · [ast-grep](https://ast-grep.github.io/).
