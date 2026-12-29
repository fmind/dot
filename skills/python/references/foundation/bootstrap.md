# Python Package Foundation

New packages only (`uv init` skipped to avoid overwrites). [github/bootstrap](../../../github/references/bootstrap.md) owns repo creation and CI.

## Choose Your Setup Tier

Follow [github/bootstrap](../../../github/references/bootstrap.md#repository-tiers-canonical-model):

- **Lean / Solo**: Keep `python`, `uv`, and `betterleaks` in [mise.toml](templates/mise.toml) with `ruff`, `ty`, locks, and `mise tasks validate`.
- Drop `dprint`, `lefthook`, `arbitre`, `shellcheck`, and `lychee`.
- **Standard / Complex**: Keep full [mise.toml](templates/mise.toml) mirroring [repo-core.toml](../../../mise/templates/repo-core.toml) with `dprint`, `lefthook`, `arbitre`, `shellcheck`, and `lychee`.
- **Docs repos**: Add `typos` and [typos.toml](../../../docs/references/site/templates/typos.toml) per [docs site mise.toml](../../../docs/references/site/templates/mise.toml).

## Workflow

### 1. Create layout

- Pick `<slug>`, `<owner>`, `<description>`, `<holder>`, underscored `<package>`, and patch pin from [tool-versions](../../../mise/references/tool-versions.md) (`n - 1` only for public PyPI libraries).

```bash
mkdir -p <slug>/src/<package> <slug>/tests
touch <slug>/src/<package>/py.typed
printf '%s\n' '<exact-python-version>' > <slug>/.python-version
cd <slug>
```

### 2. Write `pyproject.toml` and starter files

- Copy [pyproject.toml.template](templates/pyproject.toml.template), drop `[project.urls]` internally, and add `Documentation` or `Security` only when earned.
- Keep email-less `authors`, `dependencies = []`, and no `[project.scripts]`.
- Set `license = "LicenseRef-Proprietary"` privately or `MIT` publicly ([project-license](../../../github/references/project-license/GUIDE.md)).

| Destination                 | Template                                                              |
| :-------------------------- | :-------------------------------------------------------------------- |
| `src/<package>/__init__.py` | [init-library.py](templates/init-library.py)                          |
| `tests/test_library.py`     | [test_library.py.template](templates/test_library.py.template)        |
| `mise.toml`                 | [mise.toml](templates/mise.toml)                                      |
| `.gitattributes`            | [gitattributes](templates/gitattributes)                              |
| `.gitignore` / `.ignore`    | [gitignore](templates/gitignore), [ignore](templates/ignore)          |
| `AGENTS.md` (optional)      | [AGENTS.md.template](templates/AGENTS.md.template)                    |
| `.betterleaks.toml`         | [betterleaks.toml](../../../code-security/templates/betterleaks.toml) |
| `lefthook.yml` (Standard)   | [lefthook.yml](templates/lefthook.yml)                                |
| `dprint.jsonc` (Standard)   | [dprint.jsonc](../../../mise/templates/dprint.jsonc)                  |

- Pin exact versions in `mise.toml`, add `README.md` and `LICENSE`, lock, then uncomment `[tool_config] locked = true`.

```bash
mise trust && mise lock && uv lock
```

### 3. Layer profiles and qualify

- **Profiles**: [argparse](../argparse/GUIDE.md#bootstrap--starter-layout), [fastapi](../fastapi/GUIDE.md), [mlops](../../../mlops/SKILL.md), or [agent-frameworks](../../../agent-frameworks/SKILL.md).
- **Releases, claims, docs**: Use GitHub Releases per [library maintenance](GUIDE.md#library-maintenance-deltas), `pytest-claims` ([acceptance](../testing/acceptance.md)), and [docs/site](../../../docs/references/site/GUIDE.md) when earned.
- Add `.github/workflows/` ([github/ci-cd](../../../github/references/ci-cd/GUIDE.md)) with `UV_NO_EDITABLE: "1"` before `arbitre`, and add `[tasks."test:integration"]` only once marked tests exist.

```bash
mise run install && mise run all
```
