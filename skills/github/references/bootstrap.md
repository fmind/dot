---
name: bootstrap
description: "Create a new repository: location, visibility, stack composition, shared layer, checks, and first push."
---

# Repository Bootstrap

Canonical owner of repository tiers and shared scaffolding. Stack skills add only stack files, and [full-review][fr] owns ongoing upkeep.

## Repository Tiers (Canonical Model)

Public repos inherit `CODE_OF_CONDUCT`, `CONTRIBUTING`, `SECURITY`, `PULL_REQUEST_TEMPLATE`, and `FUNDING` from `<owner>/.github` ([baseline][sb]). Start solo repos at the leanest tier that fits:

| Tier                     | Typical repos                      | Local files & checks                                                                 | Opt-in layers                                                                |
| :----------------------- | :--------------------------------- | :----------------------------------------------------------------------------------- | :--------------------------------------------------------------------------- |
| **Lean / Solo**          | Scripts, private infra, small CLIs | Plain `README.md`, `LICENSE`, minimal `AGENTS.md`, lean `mise.toml` (`+betterleaks`) | Omit `dprint`, `lefthook`, `CHANGELOG`, `SECURITY.md`, `docs/`, Allure HTML  |
| **Standard / Published** | Public CLIs, libraries, services   | Full [repo-core.toml][rc], `ci` + `security` (+ `cd`), security `dependabot`         | [Acceptance specs][acc], `CHANGELOG.md` + `cliff.toml`, showcase `README.md` |
| **Complex / Team**       | Multi-capability OSS, client apps  | Standard + scoped local `SECURITY.md` (15 to 25L only for custom trust scope)        | Zensical [site][ds], `.agents/skills/`, `trivy`, `codeql`, Allure 3 HTML     |

Opt-in gates:

- `.agents/skills/` on 2nd workflow (group `> 8` under a collection).
- Rare `docs/decisions/` via [adr-rfc][adr] for irreversible choices.
- `trivy` for containers/IaC/non-`uv` only.
- Stack-native black-box acceptance specs on apps, CLIs, APIs, and agents ([Python acceptance specs][acc] with `allure-pytest` for extracted Markdown and opt-in Allure 3 HTML, or `tofu test`/Playwright/dbt elsewhere).
- Local community templates only for active external contributors or client rules.

## Workflow

1. **Decide basics**: slug, owner, visibility (private by default), tier (`Lean / Solo`, `Standard / Published`, `Complex / Team`), purpose, and path.
1. **Compose stack & shared layer**: copy stack `mise.toml` (trimmed on `Lean / Solo`, full [repo-core.toml][rc] on `Standard+`), `.gitignore`, `.ignore`, and `AGENTS.md` (stack template or [project-setup][ps]). Pin tools via [mise][mise] and commit `mise.lock`:

| Layer            | Guides & templates                                                                             | Pinned `mise.toml` tools                                  |
| :--------------- | :--------------------------------------------------------------------------------------------- | :-------------------------------------------------------- |
| **Python / ML**  | [python][py] (`foundation`, `script`, `argparse`, web/UI), [mlops][ml]                         | `python`, `uv` (Ruff/ty/pytest/deptry in `uv.lock`)       |
| **Agents / Web** | [agent-frameworks][af], [web-frontend][wf], [docs][docs] (`repository`, `site`, `adr-rfc`)     | Stack tools and `zensical` in `uv` dev deps (`docs/site`) |
| **Cloud / IaC**  | [infra][infra] (`opentofu`, `docker`, `containerize`, `kubernetes`), [gcloud][gc]              | `opentofu`, `tflint`, `terraform-docs`, `trivy`           |
| **CI & sec**     | [ci-cd][ci], [dependabot][dep], [jactionlint][ja], [code-security][cs], opt-in [SECURITY][sec] | Core tools (`shfmt`, `vale`, `git-cliff` as needed)       |

- **Composition & Actions**: `Python + infra/ + docs/ + Dockerfile` keeps Python `mise.toml` as root. Keep workflows to `ci` + `security` (+ `cd` when publishing). On personal `fmind/*` repos, reuse `fmind/.github/actions/setup-mise@v2.0.0` (locked in `.github/workflows/actions.lock` via `gh-actions-lock`) and SHA-pinned `fmind/.github/.github/workflows/mise-security.yml@<sha> # v2.0.0`. On employer or client repos, copy standalone SHA-pinned templates from [ci-cd][ci].

1. **Validate locally**: run `mise run install && mise run all`. Qualify wheels and entry points for packages.
1. **Publish when authorized**: commit (`chore: initial commit`, [commit messages][cm]), push via [repository][repo], and release `v0.1.0` ([release][rel]):

   ```bash
   gh repo create <owner>/<slug> --private --source . --push
   ```

1. **Done when**: `mise run all` passes, `README.md`/`AGENTS.md` match the tier, and zero placeholders remain.

## Gotchas

- **Keep composed `AGENTS.md`**: merge app rules into the stack template. Never overwrite it with `project-setup`'s generic template.
- **Private repos**: `<owner>/.github` does not cover them. Omit dead `Security` URLs in `pyproject.toml` without a local `SECURITY.md`.
- **No real secrets**: `.env.example` lists variable names only.

## Documentation

- [gh repo create manual](https://cli.github.com/manual/gh_repo_create) · [Agent Skills](https://agentskills.io)

[acc]: ../../python/references/testing/references/acceptance.md
[adr]: ../../docs/references/adr-rfc.md
[af]: ../../agent-frameworks/SKILL.md
[ci]: ci-cd/GUIDE.md
[cm]: ../../git-delivery/SKILL.md#commit-messages
[cs]: ../../code-security/SKILL.md
[dep]: ../templates/dependabot.yml
[docs]: ../../docs/SKILL.md
[ds]: ../../docs/references/site/GUIDE.md
[fr]: ../../full-review/SKILL.md
[gc]: ../../gcloud/SKILL.md
[infra]: ../../infra/SKILL.md
[ja]: ../templates/jactionlint.yaml
[mise]: ../../mise/SKILL.md
[ml]: ../../mlops/SKILL.md
[ps]: ../../agent-harnesses/references/project-setup.md
[py]: ../../python/SKILL.md
[rc]: ../../mise/templates/repo-core.toml
[rel]: ../../git-delivery/references/release/GUIDE.md
[repo]: repository/GUIDE.md
[sb]: repository/references/settings-baseline.md#gotchas
[sec]: ../templates/SECURITY.md
[wf]: ../../web-frontend/SKILL.md
