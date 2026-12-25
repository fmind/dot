---
name: bootstrap
description: "Create a new repository: location, visibility, stack composition, shared layer, checks, and first push."
---

# Repository Bootstrap

Canonical owner of repository tiers and shared scaffolding. Stack skills add stack files, and [update-ignores](update-ignores.md) covers ignore upkeep.

## Repository Tiers (Canonical Model)

Public repos inherit community health files from `<owner>/.github` per [baseline](repository/references/settings-baseline.md#gotchas).

| Tier               | Typical repos                      | Local files and checks                                                                                                                                        | Opt-in layers                                                           |
| :----------------- | :--------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------ | :---------------------------------------------------------------------- |
| **Lean / Solo**    | Scripts, private infra, small CLIs | `README.md`, `LICENSE`, lean `mise.toml`, optional `AGENTS.md`                                                                                                | Omit `dprint`, `lefthook`, `SECURITY`, `docs/`                          |
| **Standard**       | Public CLIs, libraries, services   | [repo-core.toml](../../mise/templates/repo-core.toml), `ci`, `security`, `dependabot`, [acceptance](../../python/references/testing/references/acceptance.md) | `README.md`, plain `docs/*.md`, Releases notes                          |
| **Complex / Team** | Multi-capability OSS, client apps  | Standard plus local [SECURITY.md](../templates/SECURITY.md) (15-25L)                                                                                          | [site](../../docs/references/site/GUIDE.md), `.agents/skills/`, `trivy` |

### Opt-in gates

- **Agent files**: Add `AGENTS.md` when earned, and `.agents/skills/` on the 2nd workflow (group `> 8`).
- **Docs**: Start with `README.md`, add plain `docs/*.md` and [adr-rfc](../../docs/references/adr-rfc.md) when earned, and reserve [site](../../docs/references/site/GUIDE.md) for hosted multi-page sites.
- **Scanners and tests**: Add `trivy` only for containers, IaC, or non-`uv` locks, and default tests to [pytest-claims](../../python/references/testing/references/acceptance.md), [go-claims](../../go/references/testing/references/acceptance.md), `tofu test`, Playwright, or dbt.
- **Team protections**: Protect `.github/`, `lefthook.yml`, `mise.toml`, and `pyproject.toml` with `CODEOWNERS` and branch protection.

## Workflow

### 1. Compose stack layers

- Pick slug, owner, visibility (private default), tier, purpose, and path, keeping one root `mise.toml` with committed `mise.lock` per [mise](../../mise/SKILL.md).
- Pull stack files from [python](../../python/SKILL.md), [go](../../go/SKILL.md), [mlops](../../mlops/SKILL.md), [agent-frameworks](../../agent-frameworks/SKILL.md), [web-frontend](../../web-frontend/SKILL.md), [docs](../../docs/SKILL.md), [infra](../../infra/SKILL.md), or [gcloud](../../gcloud/SKILL.md).
- Wire [ci-cd](ci-cd/GUIDE.md), [arbitre.yaml](../templates/arbitre.yaml), [dependabot.yml](../templates/dependabot.yml), and [code-security](../../code-security/SKILL.md) on `Standard+`.

### 2. Validate locally and publish when authorized

- Run `mise run install && mise run all` and verify `README.md` and `AGENTS.md` have zero placeholders.
- Commit per [commit messages](../../git-delivery/SKILL.md#commit-messages), push, apply [repository](repository/GUIDE.md) baseline, and release `v0.1.0` per [release](../../git-delivery/references/release/GUIDE.md).

```bash
gh repo create <owner>/<slug> --private --source . --push
```

## Gotchas

- **Keep composed `AGENTS.md`**: Merge app rules into the stack template instead of overwriting with [project-setup](../../agent-harnesses/references/project-setup.md).
- **Private repos**: `<owner>/.github` skips private repos, so omit dead `Security` URLs without a local `SECURITY.md`.
- **No real secrets**: `.env.example` lists variable names only.

## Documentation

- [gh repo create manual](https://cli.github.com/manual/gh_repo_create)
- [Agent Skills](https://agentskills.io)
