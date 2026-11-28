# Python Package Foundation

For new packages only ([bootstrap](../../../../github/references/bootstrap.md) owns repo creation/CI; existing projects keep their layout). Skip throwaway `uv init` steps: create the minimal tree directly so nothing is generated and overwritten.

## Choose Your Setup Tier

- **Lean Core** (small internal tools, local CLIs, prototypes): copy [mise.toml](../templates/mise.toml), trim `[tools]` to `python`, `uv`, and `betterleaks`, drop `dprint`/`lefthook`/`jactionlint`/`lychee`/`typos` tasks, and trim aggregate tasks (`install` without `lefthook`, `format` depending only on `format:python`, `check:format` without `dprint`, `check:local` depending only on `check:deps`, `check:format`, `check:leaks`, `check:lint`, `check:types`, plus `check:network` -> `check:vuln`, `check`, `test`, `build`, `all`).
- **Full OSS / Team** (shared services, published packages, CI repos): keep the full [mise.toml](../templates/mise.toml) inheriting [repo-core.toml](../../../../mise/templates/repo-core.toml) (+ `dprint`, `lefthook`, `jactionlint`, `lychee`, `shellcheck`, `typos`).

## Steps

1. **Select identifiers & create layout**: choose distribution `<slug>`, GitHub `<owner>`, `<description>`, `<holder>`, Python floor (`3.14` default; `3.15` for greenfield apps), underscored `<package>`, and exact Python pin from [tool-versions](../../../../mise/references/tool-versions.md):
   ```bash
   mkdir -p <slug>/src/<package> <slug>/tests
   touch <slug>/src/<package>/py.typed
   printf '%s\n' '<exact-python-version>' > <slug>/.python-version
   cd <slug>
   ```
1. **Write `pyproject.toml`**: copy [pyproject.toml.template](../templates/pyproject.toml.template), substituting placeholders (drop `[project.urls]` for non-GitHub internal packages; keep email-less `authors` for PyPI verification; add `Documentation` only when opting into a docs site). Keep `dependencies = []`, omit `[project.scripts]`, and keep `license = "LicenseRef-Proprietary"` for private repos (`MIT` only for public OSS per [project-license](../../../../github/references/project-license/GUIDE.md)).
1. **Copy starter files & lock**:
   - **Always**: [init-library.py](../templates/init-library.py) -> `src/<package>/__init__.py`, [test_library.py](../templates/test_library.py) -> `tests/test_library.py`, [mise.toml](../templates/mise.toml) (full or trimmed Lean Core), [gitignore](../templates/gitignore) -> `.gitignore`, [ignore](../templates/ignore) -> `.ignore` (non-Python noise only; Ruff and `ty` skip `.ignore` paths), [AGENTS.md.template](../templates/AGENTS.md.template) -> `AGENTS.md`, [betterleaks.toml](../../../../code-security/templates/betterleaks.toml) -> `.betterleaks.toml`, `README.md`, and `LICENSE`.
   - **Full OSS / Team**: also add [lefthook.yml](../templates/lefthook.yml) and [dprint.json](../../../../mise/templates/dprint.json).
   - Pin exact versions in `mise.toml` (strip selector comments), then run `mise trust && mise lock && uv lock`, and uncomment `[tool_config] locked = true` (`mise run install` requires `uv.lock`).
1. **Layer profile & opt-in extensions**:
   - **CLI / Web / ML / Agents**: follow [argparse](../../argparse/references/bootstrap.md), [fastapi](../../fastapi/references/bootstrap.md), [litestar](../../litestar/references/bootstrap.md), [django](../../django/references/bootstrap.md), [mlops](../../../../mlops/SKILL.md), or [agent-frameworks](../../../../agent-frameworks/SKILL.md).
   - **Releases (published OSS)**: pin `git-cliff`, copy [cliff.toml](../../../../git-delivery/templates/cliff.toml), add `CHANGELOG.md`, and add `Changelog` to `[project.urls]` ([library-maintenance](../../craft/references/library-maintenance.md)).
   - **Opt-in layers**: [openspec](../../../../openspec/SKILL.md) (multi-feature specs), [docs/site](../../../../docs/references/site/GUIDE.md) (Zensical + `mkdocstrings`), [testing/bdd](../../testing/references/bdd.md) (isolated stakeholder reports), and `[tasks."test:integration"]` only once `integration`-marked tests exist (`pytest` exits `5` on empty selection).
1. **Qualify offline**: run `mise run install && mise run all`, then install the built wheel in a fresh `uv` venv outside the repo and verify imports (plus CLI and `python -m <package>` for apps).
