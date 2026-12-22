# Python Hardening, Workspaces, & Structural Gates

Layer opt-in supply-chain hardening, workspace layout, and mechanical architecture gates onto [foundation](../GUIDE.md).

## Supply-Chain Hardening & `uv audit`

### Wheel-only installs and release cooldown

- **Wheel-only default**: `[tool.uv] no-build = true` is enabled in [pyproject.toml.template](../templates/pyproject.toml.template) to block sdist build-backend execution.
- **Selective sdist exception**: Use `no-binary-package = ["<pkg>"]` only for sdist-only packages, because it forces sdist builds on all platforms.
- **Release cooldown**: `[tool.uv] exclude-newer = "2d"` matches `mise.toml`'s `minimum_release_age = "2d"`.
- **Urgent CVE override**: Override per package via `exclude-newer-package = { "<pkg>" = false }` or an ISO date, pairing with malware checks in [uv](../GUIDE.md#uv).

### Inspecting, verifying, and triaging audits

- **Inspect environments**: Inspect `.venv/` with `uv pip show` and unset `UV_*` such as `UV_PROJECT` on sibling repos instead of `--no-config`.
- **Verify built wheels**: Export `UV_NO_EDITABLE: "1"` in CI per [library-maintenance](../../craft/references/library-maintenance.md#compatibility--release-verification).
- **Triage `uv audit`**: Upgrade first, or add advisory IDs with dated TOML comments to `[tool.uv.audit] ignore-until-fixed = ["GHSA-..."]` rather than CLI `--ignore`.

```bash
uv pip show <pkg>
uv lock --upgrade-package <pkg>
```

## Workspaces & Internal Registries

- **Shared root lockfile**: Share one root `uv.lock` across `[tool.uv.workspace]` members with `workspace = true` in `[tool.uv.sources]`.
- **Per-member checks**: Target members with `--package <member>`, run ty per member, and add opt-in `deptry` when boundaries need enforcement.
- **Private registries**: Declare internal indexes under `[[tool.uv.index]]` with `keyring-provider = "subprocess"`, never placing credentials in `pyproject.toml`.

## Architecture & Structural Gates (Opt-In)

Prefer mechanical rules over `AGENTS.md` prose once layers or recurring invariants grow.

### Module boundaries (`import-linter` default)

- **Layered contracts**: Add `import-linter` as a dev dependency and configure `[tool.importlinter]` with `root_package` and `[[tool.importlinter.contracts]]` using `layers`, `forbidden`, or `acyclic_siblings`.
- **Check wiring**: Add `lint-imports --no-logo` to the `check` task for deterministic boundary enforcement.

```bash
uv add --dev import-linter
uv run --locked lint-imports --no-logo
```

### Interface allowlists (`tach`, opt-in)

- **When to adopt**: Add `tach` only when per-module interface allowlists earn its extra footprint, then initialize `tach.toml` via `tach init` or `tach sync`.
- **Offline graph inspection**: Use `--output json` for agent parsing and `--mermaid -o -` offline, never `--web` which uploads to a remote viewer.

```bash
uv add --dev tach
uv run --locked tach check --exact
uv run --locked tach show --mermaid -o -
```

### Custom AST invariants (`ast-grep`)

- **Rule setup**: Pin `ast-grep` in `mise.toml`, re-lock, and add `sgconfig.yml` with `ruleDirs: [.ast-grep/rules]` and `testDirs: [.ast-grep/tests]`.
- **Strict rules**: Use `severity: error` with remediation `message:`, keep `--custom-languages` at `ignore`, and wire `ast-grep scan` into `check`.

```bash
ast-grep test
ast-grep scan
```

## Documentation

- [uv settings](https://docs.astral.sh/uv/reference/settings/)
- [uv workspaces](https://docs.astral.sh/uv/concepts/projects/workspaces/)
- [import-linter](https://import-linter.readthedocs.io/)
- [tach](https://docs.gauge.sh/)
- [ast-grep](https://ast-grep.github.io/)
