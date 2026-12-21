# Python Package Foundation

For new packages only ([bootstrap](../../../../github/references/bootstrap.md) owns repo creation/CI, and existing projects keep their layout). Skip throwaway `uv init` steps: create the minimal tree directly so nothing is generated and overwritten.

## Choose Your Setup Tier

Follow the canonical 3-tier model in [github/bootstrap](../../../../github/references/bootstrap.md#repository-tiers-canonical-model):

- **Lean / Solo** (small internal tools, local CLIs, prototypes): copy [mise.toml](../templates/mise.toml) and trim `[tools]` to `python`, `uv`, and `betterleaks`.
  - Drop `dprint`/`lefthook`/`arbitre` commands from `install`, `format`, and `check` (keeping `ruff`, `ty`, `uv lock --check`, `mise lock --check`, `betterleaks fs . --config .betterleaks.toml`).
- **Standard / Published & Complex** (published packages, shared services, CI repos): keep the full [mise.toml](../templates/mise.toml) inheriting [repo-core.toml](../../../../mise/templates/repo-core.toml) (+ `dprint`, `lefthook`, `arbitre`, `shellcheck`). Add `lychee`, `typos`, and [typos.toml](../../../../docs/references/site/templates/typos.toml) (`.typos.toml`) only for docs-heavy repos via `docs/references/site/templates/mise.toml`.

## Steps

1. **Select identifiers & create layout**: choose distribution `<slug>`, GitHub `<owner>`, `<description>`, `<holder>`, Python floor (`3.15` default for greenfield apps, CLIs, services, and scripts; `3.14` only for public PyPI libraries needing `n - 1` consumers), underscored `<package>`, and exact Python pin from [tool-versions](../../../../mise/references/tool-versions.md):
   ```bash
   mkdir -p <slug>/src/<package> <slug>/tests
   touch <slug>/src/<package>/py.typed
   printf '%s\n' '<exact-python-version>' > <slug>/.python-version
   cd <slug>
   ```
1. **Write `pyproject.toml`**: copy [pyproject.toml.template](../templates/pyproject.toml.template) and substitute placeholders.
   - Drop `[project.urls]` for non-GitHub internal packages, and uncomment `Security` only on public repos or repos with a local `SECURITY.md` (`<owner>/.github` does not apply to private repos).
   - Keep email-less `authors` for PyPI verification, and add `Documentation` only when opting into a docs site.
   - Keep `dependencies = []`, omit `[project.scripts]`, and keep `license = "LicenseRef-Proprietary"` for private repos (`MIT` only for public OSS per [project-license](../../../../github/references/project-license/GUIDE.md)).
1. **Copy starter files & lock**:
   - **Always**: copy [init-library.py](../templates/init-library.py) -> `src/<package>/__init__.py`, [test_library.py.template](../templates/test_library.py.template) -> `tests/test_library.py`, [mise.toml](../templates/mise.toml) (full or trimmed `Lean / Solo`), `README.md`, and `LICENSE`.
   - **Repo hygiene files**: copy [gitattributes](../templates/gitattributes) -> `.gitattributes`, [gitignore](../templates/gitignore) -> `.gitignore`, [ignore](../templates/ignore) -> `.ignore` (non-Python noise only, since Ruff and `ty` skip `.ignore` paths), [AGENTS.md.template](../templates/AGENTS.md.template) -> `AGENTS.md`, and [betterleaks.toml](../../../../code-security/templates/betterleaks.toml) -> `.betterleaks.toml`.
   - **Standard / Published & Complex**: also add [lefthook.yml](../templates/lefthook.yml) and [dprint.jsonc](../../../../mise/templates/dprint.jsonc).
   - Pin exact versions in `mise.toml` (strip selector comments), then run `mise trust && mise lock && uv lock`, and uncomment `[tool_config] locked = true` (`mise run install` requires `uv.lock`).
1. **Layer profile & opt-in extensions**:
   - **CLI / Web / ML / Agents**: follow [argparse](../../argparse/references/bootstrap.md), [fastapi](../../fastapi/references/bootstrap.md), [litestar](../../litestar/references/bootstrap.md), [django](../../django/references/bootstrap.md), [mlops](../../../../mlops/SKILL.md), or [agent-frameworks](../../../../agent-frameworks/SKILL.md).
   - **Releases (published OSS)**: publish release notes on GitHub Releases instead of maintaining `CHANGELOG.md` (link `Changelog = "https://github.com/<owner>/<slug>/releases"` in `[project.urls]` when desired), and put repo release steps in `.agents/skills/release/SKILL.md` (see [library-maintenance](../../craft/references/library-maintenance.md)).
   - **Acceptance tests (wired in starter defaults)**: `pyproject.toml`, `mise.toml`, `dprint.jsonc`, and `.gitattributes` already wire `pytest-claims` (`claims_forbid_fixtures = ["monkeypatch"]`, `mise run claims`, `"claims/"` excluded from `dprint`, and LF endings). Once you add `@claim` specs under `tests/claims/`, run `mise run claims` (with `--claims-draft` for early all-`todo` baselines) and append `--claims-check` to `[tasks.test]` ([testing/acceptance](../../testing/references/acceptance.md)).
   - **Docs & integration tasks**: add [docs/site](../../../../docs/references/site/GUIDE.md) (Zensical + `mkdocstrings`) when user docs outgrow `README.md`, and add `[tasks."test:integration"]` only once `integration`-marked tests exist (`pytest` exits `5` on empty selection).
1. **Qualify offline**: scaffold `.github/workflows/` (via [github/ci-cd](../../../../github/references/ci-cd/GUIDE.md)) before running `arbitre --strict-exit`, then run `mise run install && mise run all` (CI verifies the built wheel automatically via `UV_NO_EDITABLE: "1"`; see [PyPI publishing](pypi.md)).
