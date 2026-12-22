# Python Package Foundation

Use this guide for new packages only, while [github/bootstrap](../../../../github/references/bootstrap.md) owns repo creation and CI.

Skip `uv init` and create the minimal tree directly so nothing is overwritten.

## Choose Your Setup Tier

Follow the 3-tier model in [github/bootstrap](../../../../github/references/bootstrap.md#repository-tiers-canonical-model).

### Lean / Solo

- **Scope**: Internal tools, local CLIs, and prototypes.
- **Tools**: Copy [mise.toml](../templates/mise.toml), keeping only `python`, `uv`, and `betterleaks`.
- **Tasks**: Drop dprint, lefthook, and arbitre from `install`, `format`, and `check`.
- **Kept checks**: Keep `ruff`, `ty`, `uv lock --check`, `mise lock --check`, `mise tasks validate`, `betterleaks config check`, and `betterleaks fs . --config .betterleaks.toml`.

### Standard / Published and Complex

- **Scope**: Published packages, shared services, and CI repos.
- **Full tasks**: Keep [mise.toml](../templates/mise.toml) mirroring [repo-core.toml](../../../../mise/templates/repo-core.toml) with dprint, lefthook, arbitre, and shellcheck.
- **Docs repos**: Add `lychee`, `typos`, and [typos.toml](../../../../docs/references/site/templates/typos.toml) via [docs site mise.toml](../../../../docs/references/site/templates/mise.toml).

## Workflow

### 1. Select identifiers and create layout

- Pick `<slug>`, `<owner>`, `<description>`, `<holder>`, underscored `<package>`, and patch pin from [tool-versions](../../../../mise/references/tool-versions.md).
- Default Python to the current minor from `mise.toml`, using `n - 1` only for public PyPI libraries needing broader consumers.

```bash
mkdir -p <slug>/src/<package> <slug>/tests
touch <slug>/src/<package>/py.typed
printf '%s\n' '<exact-python-version>' > <slug>/.python-version
cd <slug>
```

### 2. Write `pyproject.toml`

- Copy [pyproject.toml.template](../templates/pyproject.toml.template) and replace placeholders.
- Drop `[project.urls]` on internal packages, add `Documentation` only for docs sites, and uncomment `Security` only on public repos or with a local `SECURITY.md`.
- Keep email-less `authors`, `dependencies = []`, and omit `[project.scripts]`.
- Keep `license = "LicenseRef-Proprietary"` on private repos, using `MIT` only for public OSS per [project-license](../../../../github/references/project-license/GUIDE.md).

### 3. Copy starter files and lock

- **Core**: Copy [init-library.py](../templates/init-library.py) (`src/<package>/__init__.py`), [test_library.py.template](../templates/test_library.py.template) (`tests/test_library.py`), [mise.toml](../templates/mise.toml), `README.md`, and `LICENSE`.
- **Hygiene**: Copy [gitattributes](../templates/gitattributes), [gitignore](../templates/gitignore), [ignore](../templates/ignore) (non-Python noise only, since Ruff and ty skip it), [AGENTS.md.template](../templates/AGENTS.md.template), and [betterleaks.toml](../../../../code-security/templates/betterleaks.toml).
- **Standard extras**: Add [lefthook.yml](../templates/lefthook.yml) and [dprint.jsonc](../../../../mise/templates/dprint.jsonc).
- **Lock**: Replace selector comments with exact pins in `mise.toml`, lock, then uncomment `[tool_config] locked = true`.

```bash
mise trust && mise lock && uv lock
```

### 4. Layer profile and opt-in extensions

- **Profiles**: Follow [argparse](../../argparse/GUIDE.md#1-bootstrap-the-package-or-script), [fastapi](../../fastapi/references/bootstrap.md), [litestar](../../litestar.md), [django](../../django/references/bootstrap.md), [mlops](../../../../mlops/SKILL.md), or [agent-frameworks](../../../../agent-frameworks/SKILL.md).
- **Releases**: Use GitHub Releases instead of `CHANGELOG.md`, putting steps in `.agents/skills/release/SKILL.md` per [library-maintenance](../../craft/references/library-maintenance.md).
- **Claims**: Starters wire `pytest-claims` (`claims_forbid_fixtures = ["monkeypatch"]`, `mise run claims`, dprint ignore, LF endings), so run `mise run claims` (with `--claims-draft` for `todo` baselines) and add `--claims-check` to `[tasks.test]` per [acceptance](../../testing/references/acceptance.md).
- **Docs and integration**: Add [docs/site](../../../../docs/references/site/GUIDE.md) when outgrowing `README.md`, and add `[tasks."test:integration"]` only once `integration`-marked tests exist (pytest exits `5` when empty).

### 5. Qualify offline

- Scaffold `.github/workflows/` via [github/ci-cd](../../../../github/references/ci-cd/GUIDE.md) before `arbitre --strict-exit`.
- CI tests the built wheel via `UV_NO_EDITABLE: "1"` per [library-maintenance](../../craft/references/library-maintenance.md#compatibility--release-verification).

```bash
mise run install && mise run all
```
