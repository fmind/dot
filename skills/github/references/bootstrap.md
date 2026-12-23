---
name: bootstrap
description: "Create a new repository: location, visibility, stack composition, shared layer, checks, and first push."
---

# Repository Bootstrap

Canonical owner of repository tiers and shared scaffolding.

Stack skills add only stack files, and [full-review][fr] owns upkeep.

## Repository Tiers (Canonical Model)

Public repos inherit community health files from `<owner>/.github` per [baseline][sb].

Start solo repos at the leanest tier that fits:

| Tier               | Typical repos                      | Local files and checks                                                  | Opt-in layers                                           |
| :----------------- | :--------------------------------- | :---------------------------------------------------------------------- | :------------------------------------------------------ |
| **Lean / Solo**    | Scripts, private infra, small CLIs | `README.md`, `LICENSE`, lean `mise.toml`, optional `AGENTS.md`          | Omit `dprint`, `lefthook`, `SECURITY`, `docs/`          |
| **Standard**       | Public CLIs, libraries, services   | [repo-core.toml][rc], `ci`, `security`, `dependabot`, [acceptance][acc] | Showcase `README.md`, plain `docs/*.md`, Releases notes |
| **Complex / Team** | Multi-capability OSS, client apps  | Standard plus local `SECURITY.md` (15-25L)                              | [site][ds], `.agents/skills/`, `trivy`                  |

### Opt-in gates

- **Agent files**: Add `AGENTS.md` when earned, and `.agents/skills/` on the 2nd workflow (group `> 8`).
- **Docs and community**: Start with `README.md`, add plain `docs/*.md` and [adr-rfc][adr] notes for irreversible choices when earned, and reserve [site][ds] for hosted multi-page sites (discouraged by default on Go repos, which use `pkg.go.dev`), plus local community files for external contributors.
- **Scanners**: Add `trivy` only for containers, IaC, or non-`uv` locks.
- **Acceptance tests**: Default apps, CLIs, APIs, and agents to [pytest-claims][acc], [go-claims][gacc], `tofu test`, Playwright, or dbt.
- **Team protections**: Protect `.github/`, `lefthook.yml`, `mise.toml`, and `pyproject.toml` with `CODEOWNERS` and branch protection.

## Workflow

### 1. Decide basics and compose stack layers

- Lock slug, owner, visibility (private by default), tier, purpose, and path.
- Copy stack `mise.toml` ([repo-core.toml][rc] on `Standard+`), `.gitignore`, and `.ignore`, pinning tools via [mise][mise] and committing `mise.lock`.
- For mixed stacks, keep the primary `mise.toml` at root with `ci` and `security` (plus `cd` when publishing) per [ci-cd][ci].

| Layer            | Guides                                                                               | Pinned `mise.toml` tools                                               |
| :--------------- | :----------------------------------------------------------------------------------- | :--------------------------------------------------------------------- |
| **Python / ML**  | [python][py], [mlops][ml]                                                            | `python`, `uv`                                                         |
| **Go**           | [go][go]                                                                             | `go`, `golangci-lint`, `gotestsum`, `goreleaser`                       |
| **Agents / Web** | [agent-frameworks][af], [web-frontend][wf], [docs][docs]                             | Stack tools, opt-in `zensical` in `uv`                                 |
| **Cloud / IaC**  | [infra][infra], [gcloud][gc]                                                         | `opentofu`, `tflint`, `terraform-docs`, `trivy`                        |
| **CI & sec**     | [ci-cd][ci], [dependabot][dep], [arbitre][arb], [code-security][cs], [SECURITY][sec] | `arbitre`, `betterleaks`, `dprint`, `lefthook`, `lychee`, `shellcheck` |

### 2. Validate locally

- Run `mise run install && mise run all`, and qualify wheels and entry points for packages.
- Confirm `README.md` and any `AGENTS.md` match the chosen tier with zero placeholders.

### 3. Publish when authorized

- Commit (`chore: initial commit` per [commit messages][cm]), push, apply [repository][repo] baseline, and release `v0.1.0` per [release][rel].

```bash
gh repo create <owner>/<slug> --private --source . --push
```

## Gotchas

- **Keep composed `AGENTS.md`**: Merge app rules into the stack template instead of overwriting with [project-setup][ps].
- **Private repos**: `<owner>/.github` skips private repos, so omit dead `Security` URLs without a local `SECURITY.md`.
- **No real secrets**: `.env.example` lists variable names only.

## Documentation

- [gh repo create manual](https://cli.github.com/manual/gh_repo_create)
- [Agent Skills](https://agentskills.io)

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
[gacc]: ../../go/references/testing/references/acceptance.md
[gc]: ../../gcloud/SKILL.md
[go]: ../../go/SKILL.md
[infra]: ../../infra/SKILL.md
[arb]: ../templates/arbitre.yaml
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
