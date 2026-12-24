# Python Package Foundation

New packages only (`uv init` skipped to avoid overwrites). [github/bootstrap](../../../../github/references/bootstrap.md) owns repo creation and CI.

## Choose Your Setup Tier

Follow [github/bootstrap](../../../../github/references/bootstrap.md#repository-tiers-canonical-model):

- **Lean / Solo** (internal tools, prototypes): Keep `python`, `uv`, and `betterleaks` in [mise.toml](../templates/mise.toml) with `ruff`, `ty`, locks, `mise tasks validate`, and `betterleaks`.
- Drop `dprint`, `lefthook`, `arbitre`, and `lychee` for Lean / Solo repos.
- **Standard / Complex** (published packages, services, CI): Keep full [mise.toml](../templates/mise.toml) mirroring [repo-core.toml](../../../../mise/templates/repo-core.toml) with `dprint`, `lefthook`, `arbitre`, `shellcheck`, and `lychee`.
- **Docs repos**: Add `typos` and [typos.toml](../../../../docs/references/site/templates/typos.toml) per [docs site mise.toml](../../../../docs/references/site/templates/mise.toml).

## Workflow

### 1. Create layout

- Pick `<slug>`, `<owner>`, `<description>`, `<holder>`, underscored `<package>`, and patch pin from [tool-versions](../../../../mise/references/tool-versions.md) (`n - 1` only for public PyPI libraries).

```bash
mkdir -p <slug>/src/<package> <slug>/tests
touch <slug>/src/<package>/py.typed
printf '%s\n' '<exact-python-version>' > <slug>/.python-version
cd <slug>
```

### 2. Write `pyproject.toml`

- Copy [pyproject.toml.template](../templates/pyproject.toml.template), drop `[project.urls]` internally, add `Documentation`/`Security` only when earned, keep email-less `authors`, `dependencies = []`, and no `[project.scripts]`.
- Set `license = "LicenseRef-Proprietary"` privately or `MIT` for public OSS ([project-license](../../../../github/references/project-license/GUIDE.md)).

### 3. Copy starter files and lock

| Destination                 | Template                                                                 |
| :-------------------------- | :----------------------------------------------------------------------- |
| `src/<package>/__init__.py` | [init-library.py](../templates/init-library.py)                          |
| `tests/test_library.py`     | [test_library.py.template](../templates/test_library.py.template)        |
| `mise.toml`                 | [mise.toml](../templates/mise.toml)                                      |
| `.gitattributes`            | [gitattributes](../templates/gitattributes)                              |
| `.gitignore` / `.ignore`    | [gitignore](../templates/gitignore), [ignore](../templates/ignore)       |
| `AGENTS.md`                 | [AGENTS.md.template](../templates/AGENTS.md.template)                    |
| `.betterleaks.toml`         | [betterleaks.toml](../../../../code-security/templates/betterleaks.toml) |
| `lefthook.yml` (Standard)   | [lefthook.yml](../templates/lefthook.yml)                                |
| `dprint.jsonc` (Standard)   | [dprint.jsonc](../../../../mise/templates/dprint.jsonc)                  |

- Pin exact versions in `mise.toml`, add `README.md` and `LICENSE`, lock, then uncomment `[tool_config] locked = true`.

```bash
mise trust && mise lock && uv lock
```

### 4. Layer profiles and extensions

- **Profiles**: [argparse](../../argparse/GUIDE.md#1-bootstrap-the-package-or-script), [fastapi](../../fastapi/references/bootstrap.md), [mlops](../../../../mlops/SKILL.md), or [agent-frameworks](../../../../agent-frameworks/SKILL.md).
- **Releases, claims, docs**: Use GitHub Releases (`.agents/skills/release/SKILL.md` per [library-maintenance](../../craft/references/library-maintenance.md)) and `pytest-claims` ([acceptance](../../testing/references/acceptance.md)).
- Add [docs/site](../../../../docs/references/site/GUIDE.md) when earned, and `[tasks."test:integration"]` only once marked tests exist.

### 5. Qualify offline

- Add `.github/workflows/` ([github/ci-cd](../../../../github/references/ci-cd/GUIDE.md)) before `arbitre --strict-exit`. CI sets `UV_NO_EDITABLE: "1"` ([library-maintenance](../../craft/references/library-maintenance.md#compatibility--release-verification)).

```bash
mise run install && mise run all
```
