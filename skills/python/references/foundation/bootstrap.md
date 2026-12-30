# Python Package Bootstrap

Scaffold a new Python repo (`uv init` skipped to avoid overwrites). [github/bootstrap](../../../github/references/bootstrap.md) owns repo creation and CI.

## Choose Your Setup Mode

- **Customer plain `uv` (no `mise`)**: Copy `pyproject.toml`, `.gitignore`, `.python-version`, and `src/<package>/__init__.py`.
  - Run `uv sync`, `ruff`, `ty`, and `pytest` directly.
- **Standard (`mise` + guardrails)**: Copy self-contained [mise.toml](../../templates/mise.toml) plus the shared files below.

## Workflow

### 1. Create layout

Pick `<slug>`, `<owner>`, `<description>`, `<holder>`, underscored `<package>`, and latest stable Python minor (`<python_major_minor>`).

```bash
mkdir -p <slug>/src/<package> <slug>/tests
touch <slug>/src/<package>/py.typed
python3 -c 'import sys; print(f"{sys.version_info.major}.{sys.version_info.minor}.{sys.version_info.micro}")' > <slug>/.python-version
cd <slug>
```

### 2. Copy starter files

| Destination                   | Template                                                                                                                                                                                                                                                 |
| :---------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `pyproject.toml`              | [pyproject.toml.template](../../templates/pyproject.toml.template)                                                                                                                                                                                       |
| `src/<package>/__init__.py`   | [init-library.py](../../templates/init-library.py) (or [init-cli.py](../../templates/argparse/init-cli.py) / [init.py.template](../../templates/fastapi/init.py.template))                                                                               |
| `.gitignore`                  | [gitignore](../../templates/gitignore)                                                                                                                                                                                                                   |
| `mise.toml` (`mise` repos)    | [mise.toml](../../templates/mise.toml)                                                                                                                                                                                                                   |
| `.betterleaks.toml`           | [betterleaks.toml](../../../code-security/templates/betterleaks.toml)                                                                                                                                                                                    |
| `lefthook.yml` (Standard)     | [lefthook.yml](../../../git-delivery/templates/lefthook.yml) + [Python delta](../../../git-delivery/references/lefthook.md#stack-formatter-deltas)                                                                                                       |
| `dprint.jsonc`, `lychee.toml` | [dprint.jsonc.template](../../../mise/templates/dprint.jsonc.template), [lychee.toml](../../../mise/templates/lychee.toml)                                                                                                                               |
| `AGENTS.md`                   | [AGENTS.md.template](../../templates/AGENTS.md.template)                                                                                                                                                                                                 |
| `.github/` (Standard)         | [ci-python.yml](../../../github/templates/workflows/ci-python.yml), [security.yml](../../../github/templates/workflows/security.yml), [arbitre.yaml](../../../github/templates/arbitre.yaml), [dependabot.yml](../../../github/templates/dependabot.yml) |

- Set `license = "LicenseRef-Proprietary"` privately or `MIT` publicly ([github/bootstrap](../../../github/references/bootstrap.md#licenses)), and swap `gomod` to `uv` in `dependabot.yml`.
- Uncomment `[tool_config] locked = true` in `mise.toml` after locking.

### 3. Lock, pin, and verify

```bash
git init -b main
uv lock
# Standard mise repos:
mise trust -y && mise lock && mise install
dprint config add --checksum --minimum-dependency-age P2D npm:dprint-plugin-yaml npm:@dprint/json npm:@dprint/markdown npm:@dprint/toml
arbitre update --apply
mise run install && mise run all
```
