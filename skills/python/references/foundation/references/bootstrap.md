# Python Package Foundation

For new packages only ([bootstrap](../../../../github/references/bootstrap.md) owns repo creation/CI, and existing projects keep their layout). Skip throwaway `uv init` steps: create the minimal tree directly so nothing is generated and overwritten.

## Choose Your Setup Tier

Follow the canonical 3-tier model in [github/bootstrap](../../../../github/references/bootstrap.md#repository-tiers-canonical-model):

- **Lean / Solo** (small internal tools, local CLIs, prototypes): copy [mise.toml](../templates/mise.toml), trim `[tools]` to `python`, `uv`, and `betterleaks`, drop `dprint`/`lefthook`/`jactionlint` tasks, and trim aggregate tasks (`install` without `lefthook`, `format` -> `format:python`, `check:format` without `dprint`, `check:local` -> `check:deps`, `check:format`, `check:leaks`, `check:lint`, `check:types`, plus `check:network` -> `check:vuln`, `check`, `test`, `build`, `all`).
- **Standard / Published & Complex** (published packages, shared services, CI repos): keep the full [mise.toml](../templates/mise.toml) inheriting [repo-core.toml](../../../../mise/templates/repo-core.toml) (+ `dprint`, `lefthook`, `jactionlint`, `shellcheck`). Add `lychee` and `typos` only for docs-heavy repos via `docs/references/site/templates/mise.toml`.

## Steps

1. **Select identifiers & create layout**: choose distribution `<slug>`, GitHub `<owner>`, `<description>`, `<holder>`, Python floor (`3.14` default, or `3.15` for greenfield apps), underscored `<package>`, and exact Python pin from [tool-versions](../../../../mise/references/tool-versions.md):
   ```bash
   mkdir -p <slug>/src/<package> <slug>/tests
   touch <slug>/src/<package>/py.typed
   printf '%s\n' '<exact-python-version>' > <slug>/.python-version
   cd <slug>
   ```
1. **Write `pyproject.toml`**: copy [pyproject.toml.template](../templates/pyproject.toml.template) and substitute placeholders. Drop `[project.urls]` for non-GitHub internal packages, uncomment `Security` only on public repos or repos with a local `SECURITY.md` (since `<owner>/.github` does not apply to private repos), keep email-less `authors` for PyPI verification, and add `Documentation` only when opting into a docs site. Keep `dependencies = []`, omit `[project.scripts]`, and keep `license = "LicenseRef-Proprietary"` for private repos (`MIT` only for public OSS per [project-license](../../../../github/references/project-license/GUIDE.md)).
1. **Copy starter files & lock**:
   - **Always**: [init-library.py](../templates/init-library.py) -> `src/<package>/__init__.py`, [test_library.py](../templates/test_library.py) -> `tests/test_library.py`, [mise.toml](../templates/mise.toml) (full or trimmed `Lean / Solo`), [gitignore](../templates/gitignore) -> `.gitignore`, [ignore](../templates/ignore) -> `.ignore` (non-Python noise only, since Ruff and `ty` skip `.ignore` paths), [AGENTS.md.template](../templates/AGENTS.md.template) -> `AGENTS.md`, [betterleaks.toml](../../../../code-security/templates/betterleaks.toml) -> `.betterleaks.toml`, `README.md`, and `LICENSE`.
   - **Standard / Published & Complex**: also add [lefthook.yml](../templates/lefthook.yml) and [dprint.json](../../../../mise/templates/dprint.json).
   - Pin exact versions in `mise.toml` (strip selector comments), then run `mise trust && mise lock && uv lock`, and uncomment `[tool_config] locked = true` (`mise run install` requires `uv.lock`).
1. **Layer profile & opt-in extensions**:
   - **CLI / Web / ML / Agents**: follow [argparse](../../argparse/references/bootstrap.md), [fastapi](../../fastapi/references/bootstrap.md), [litestar](../../litestar/references/bootstrap.md), [django](../../django/references/bootstrap.md), [mlops](../../../../mlops/SKILL.md), or [agent-frameworks](../../../../agent-frameworks/SKILL.md).
   - **Releases (published OSS)**: pin `git-cliff`, copy [cliff.toml](../../../../git-delivery/templates/cliff.toml), add `CHANGELOG.md`, and add `Changelog` to `[project.urls]` ([library-maintenance](../../craft/references/library-maintenance.md)).
   - **Acceptance specs & opt-in layers**: add black-box `tests/acceptance/` ([testing/acceptance](../../testing/references/acceptance.md)) on apps, CLIs, APIs, and agents (adding `allure-pytest` for extracted Markdown specs and keeping `npm:allure` HTML compilation opt-in), add [docs/site](../../../../docs/references/site/GUIDE.md) (Zensical + `mkdocstrings`) when user docs outgrow `README.md`, and add `[tasks."test:integration"]` only once `integration`-marked tests exist (`pytest` exits `5` on empty selection).
1. **Qualify offline**: run `mise run install && mise run all`, then install the built wheel in a fresh `uv` venv outside the repo and verify imports (plus CLI and `python -m <package>` for apps).
