---
name: bootstrap
description: "Create a new repository: location, visibility, stack composition, shared layer, checks, and first push."
---

# Repository Bootstrap

Canonical owner of repository tiers and shared scaffolding; stack skills add only stack files, and [full-review][fr] owns ongoing upkeep.

## Repository Tiers (Canonical Model)

Public repos inherit `CODE_OF_CONDUCT`, `CONTRIBUTING`, `SECURITY`, `PULL_REQUEST_TEMPLATE`, and `FUNDING` from `<owner>/.github` ([baseline][sb]). Start solo repos at the leanest tier that fits:

| Tier                     | Typical repos                      | Local files & checks                                                                 | Opt-in layers                                                               |
| :----------------------- | :--------------------------------- | :----------------------------------------------------------------------------------- | :-------------------------------------------------------------------------- |
| **Lean / Solo**          | Scripts, private infra, small CLIs | Plain `README.md`, `LICENSE`, minimal `AGENTS.md`, lean `mise.toml` (`+betterleaks`) | Omit `dprint`, `lefthook`, `CHANGELOG`, `SECURITY.md`, `openspec`, `docs/`  |
| **Standard / Published** | Public CLIs, libraries, services   | Full [repo-core.toml][rc], `ci` + `security` (+ `cd`), security `dependabot`         | `CHANGELOG.md` + `cliff.toml` (versioned releases), showcase `README.md`    |
| **Complex / Team**       | Multi-capability OSS, client apps  | Standard + scoped local `SECURITY.md` (15 to 25L only for custom trust scope)        | `openspec/`, Zensical [site][ds], `.agents/skills/`, `trivy`, `codeql`, BDD |

Opt-in gates: `.agents/skills/` on 2nd workflow (group `> 8` under a collection); `openspec/` when contracts outgrow `< 1,000`-token `AGENTS.md` (rare `docs/decisions/` via [adr-rfc][adr]); `trivy` for containers/IaC/non-`uv` only; [BDD][bdd] for stakeholder reports only; local community templates only for active external contributors or client rules.

## Workflow

1. **Decide basics**: slug, owner, visibility (private by default), tier (`Lean / Solo`, `Standard / Published`, `Complex / Team`), purpose, and path.
1. **Compose stack & shared layer**: copy stack `mise.toml` (trimmed on `Lean / Solo`, full [repo-core.toml][rc] on `Standard+`), `.gitignore`, `.ignore`, `AGENTS.md` (stack template or [project-setup][ps]); pin via [mise][mise] and commit `mise.lock`:

| Layer            | Guides & templates                                                                             | Pinned `mise.toml` tools                               |
| :--------------- | :--------------------------------------------------------------------------------------------- | :----------------------------------------------------- |
| **Python / ML**  | [python][py] (`foundation`, `script`, `argparse`, web/UI), [mlops][ml]                         | `python`, `uv` (Ruff/ty/pytest/deptry in `uv.lock`)    |
| **Agents / Web** | [agent-frameworks][af], [web-frontend][wf], [docs][docs] (`repository`, `site`, `adr-rfc`)     | Stack tools; `zensical` in `uv` dev deps (`docs/site`) |
| **Cloud / IaC**  | [containers][ct], [gcloud][gc], [infra-as-code][iac]                                           | `opentofu`, `tflint`, `terraform-docs`, `trivy`        |
| **CI & sec**     | [ci-cd][ci], [dependabot][dep], [jactionlint][ja], [code-security][cs], opt-in [SECURITY][sec] | Core tools (`shfmt`, `vale`, `git-cliff` as needed)    |

- **Composition & Actions**: `Python + infra/ + docs/ + Dockerfile` keeps Python `mise.toml` as root; keep workflows to `ci` + `security` (+ `cd` when publishing). On personal `fmind/*` repos, call SHA-pinned `fmind/.github` workflows (`mise-ci.yml`, `mise-security.yml`, `setup-mise`); on employer or client repos, copy standalone templates from [ci-cd][ci].

1. **Validate locally**: run `mise run install && mise run all`; qualify wheels and entry points for packages.
1. **Publish when authorized**: commit (`chore: initial commit`, [commit messages][cm]), push via [repository][repo], and release `v0.1.0` ([release][rel]):

   ```bash
   gh repo create <owner>/<slug> --private --source . --push
   ```

1. **Done when**: `mise run all` passes, `README.md`/`AGENTS.md` match the tier, and zero placeholders remain.

## Gotchas

- **Keep composed `AGENTS.md`**: merge app rules into the stack template; never overwrite with `project-setup`'s generic template.
- **Private repos**: `<owner>/.github` does not cover them; omit dead `Security` URLs in `pyproject.toml` without a local `SECURITY.md`.
- **No real secrets**: `.env.example` lists variable names only.

## Documentation

- [gh repo create manual](https://cli.github.com/manual/gh_repo_create) · [Agent Skills](https://agentskills.io)

[adr]: ../../docs/references/adr-rfc.md
[af]: ../../agent-frameworks/SKILL.md
[bdd]: ../../python/references/testing/references/bdd.md
[ci]: ci-cd/GUIDE.md
[cm]: ../../git-delivery/SKILL.md#commit-messages
[cs]: ../../code-security/SKILL.md
[ct]: ../../containers/SKILL.md
[dep]: ../templates/dependabot.yml
[docs]: ../../docs/SKILL.md
[ds]: ../../docs/references/site/GUIDE.md
[fr]: ../../full-review/SKILL.md
[gc]: ../../gcloud/SKILL.md
[iac]: ../../infra-as-code/SKILL.md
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
