---
name: bootstrap
description: "Create a new repository: location, visibility, stack composition, shared layer, checks, and first push."
---

# Repository Bootstrap

Compose the selected foundation and application owner, then add the shared layer; [full-review][fr] owns recurring upkeep afterwards.

## Repository Tiers

Start at **Tier 1** by default; add Tier 2 or Tier 3 layers only when the repo genuinely needs them:

| Tier                          | Target repos                                  | Layers & opt-in skills                                                                                                               |
| ----------------------------- | --------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| **1 · Core (default)**        | CLIs, libs, scripts, APIs, agents, data/ML    | Guardrails ([repo-core.toml][rc], `ruff`/`ty`/`deptry`), strict `pytest` (85% branch cov), lean `AGENTS.md`, `README.md`.            |
| **2 · Multi-Feature**         | Multi-capability products, published packages | Opt-in [openspec][os] (specs + mini-ADRs; `docs/` UX-only; rare `docs/decisions/` via [adr-rfc][adr]), `git-cliff` ([release][rel]). |
| **3 · Public / Stakeholders** | OSS doc portals, stakeholder deliveries       | Opt-in Zensical docs ([docs/site][ds]) and isolated BDD+Allure (`features/` + `tests/bdd/` via [testing/bdd][bdd]).                  |

Opt-in triggers: `.agents/skills/` on the 2nd repeated workflow; `openspec/` when contracts outgrow a `< 1,000`-token `AGENTS.md`; BDD+Allure only for stakeholder reporting.

## Workflow

1. **Decide basics**: slug (lowercase, hyphens), owner, visibility (private by default), tier, purpose, and target path. Ask only for consequential unknowns.
1. **Compose stack & shared layer**: copy stack `mise.toml` (sharing [repo-core.toml][rc]), `lefthook.yml`, `.gitignore`, `.ignore`, `AGENTS.md`; pin tools via [mise][mise] (`mise use --path mise.toml --pin <tool>`) and commit `mise.lock`:

| Layer            | Guides & templates                                                                      | Pinned `mise.toml` tools                                                            |
| ---------------- | --------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------- |
| **Python / ML**  | [python][py] (`foundation`, `script`, `argparse`, web/UI), [mlops][ml]                  | `python`, `uv` (Ruff, ty, pytest, pytest-randomly, deptry in `pyproject.toml`)      |
| **Web / Agents** | [web-frontend][wf], [agent-frameworks][af] (`google-adk`, `mcp`/`a2a`/`acp`)            | Per stack                                                                           |
| **Docs / IaC**   | [docs][docs], [infra-as-code][iac], [containers][ct], [gcloud][gc]                      | `trivy`, `opentofu`, `tflint`, `terraform-docs`, `kubectl`/`helm`, `typst`          |
| **Repo core**    | [repo-core.toml][rc], [license][lic], [lefthook][lh], [project-setup][ps], `dprint`     | `betterleaks`, `dprint`, `jactionlint`, `lefthook`, `lychee`, `shellcheck`, `typos` |
| **CI & sec**     | [ci-cd][ci], [dependabot][dep], [jactionlint][ja], [code-security][cs], [SECURITY][sec] | Core tools (`shfmt`, `vale`, `git-cliff` as needed)                                 |

- **Composition rules**: `Python + infra/ + docs/ + Dockerfile` keeps Python `mise.toml` as root; `docs.yml` runs `check:local` + `build:docs` on both Python and standalone docs repos; add root `SECURITY.md` only when custom scope applies or `<owner>/.github/SECURITY.md` is absent ([baseline][sb]).

1. **Validate locally**: run `mise run install && mise run all`; qualify wheels and entry points for packages.
1. **Publish & ship when authorized**: commit (`chore: initial commit`, [commit messages][cm]), push via [repository][repo], release `v0.1.0` ([release][rel]), and deploy:

   ```bash
   gh repo create <owner>/<slug> --private --source . --push
   ```

1. **Done when**: `mise run all` (and CI) passes, `README.md`/`AGENTS.md` meet standards, and zero placeholders remain.

## Gotchas

- **Keep composed `AGENTS.md`**: merge app rules into foundation; never overwrite with `project-setup`'s template.
- **Never scaffold real secrets**: `.env.example` lists variable names only.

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
[lh]: ../../git-delivery/references/lefthook.md
[lic]: project-license/GUIDE.md
[mise]: ../../mise/SKILL.md
[ml]: ../../mlops/SKILL.md
[os]: ../../openspec/SKILL.md
[ps]: ../../agent-harnesses/references/project-setup.md
[py]: ../../python/SKILL.md
[rc]: ../../mise/templates/repo-core.toml
[rel]: ../../git-delivery/references/release/GUIDE.md
[repo]: repository/GUIDE.md
[sb]: repository/references/settings-baseline.md#gotchas
[sec]: ../templates/SECURITY.md
[wf]: ../../web-frontend/SKILL.md
