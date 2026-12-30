---
name: bootstrap
description: "Create a new repository: location, visibility, license, stack composition, shared layer, and first push."
---

# Repository Bootstrap

Canonical owner of repository tiers, licensing, and shared scaffolding. Stack skills add stack files, and [update-ignores](update-ignores.md) covers ignore upkeep.

## Repository Tiers (Canonical Model)

Public repos inherit community health files (`SECURITY.md`, code of conduct) from `<owner>/.github` per [repository](repository.md).

| Tier               | Typical repos                      | Local files and checks                                                                  | Opt-in layers                                              |
| :----------------- | :--------------------------------- | :-------------------------------------------------------------------------------------- | :--------------------------------------------------------- |
| **Lean / Solo**    | Scripts, private infra, small CLIs | `README.md`, `AGENTS.md`, `LICENSE`, lean `mise.toml`, `mise.lock`, `.betterleaks.toml` | Omit `dprint`, `lefthook`, `arbitre`, `docs/`              |
| **Standard**       | Public CLIs, libraries, services   | Standard `mise.toml`, `lefthook.yml`, `dprint.jsonc`, `lychee.toml`, `ci`, `security`   | `README.md`, plain `docs/*.md`, GitHub Releases            |
| **Complex / Team** | Multi-capability OSS, client apps  | Standard plus `CODEOWNERS` and branch protection on `.github/`, `mise.toml`, manifests  | [site](../../docs/references/site.md), `.agents/`, `trivy` |

### Licenses

- **Public code**: Copy [MIT](../templates/MIT) (`SPDX: MIT`), replacing `<year>` and `<holder>`.
- **Public prose / courses**: Use `CC-BY-4.0` unless the repo mixes executable code (then MIT).
- **Private / client repos**: Write a 1-line `All rights reserved` `LICENSE`, and never expose client names publicly.
- **Python proprietary metadata**: Set `license = "LicenseRef-Proprietary"` in private Python `pyproject.toml` files.

### Opt-in gates

- **Agent files**: Include a lean `AGENTS.md` (50 lines max per [docs/repository](../../docs/references/repository/GUIDE.md#project-agentsmd)), and add `.agents/skills/` on the 2nd recurring workflow.
- **Docs**: Start with `README.md`, add plain `docs/*.md` and [adr-rfc](../../docs/references/adr-rfc.md) when earned, and reserve [site](../../docs/references/site.md) for hosted multi-page sites.
- **Scanners**: Add `trivy` when shipping containers, OpenTofu, or multi-ecosystem lockfiles.
- **Team protections**: Protect `.github/`, `lefthook.yml`, `mise.toml`, `go.mod`, and `pyproject.toml` with `CODEOWNERS` and branch protection.

## Workflow

### 1. Compose stack layers

- Pick slug, owner, visibility (private default), tier, purpose, and path, keeping one root `mise.toml` with committed `mise.lock` per [mise](../../mise/SKILL.md).
- Default personal `fmind` repos to Go per [fmind-repositories](../../fmind-repositories/SKILL.md), using Python when data, ML, or client rules require it and keeping shell minimal.
- Pull stack files from [go](../../go/SKILL.md), [python](../../python/SKILL.md), [mlops](../../mlops/SKILL.md), [agent-frameworks](../../agent-frameworks/SKILL.md), [web-frontend](../../web-frontend/SKILL.md), [docs](../../docs/SKILL.md), [infra](../../infra/SKILL.md), or [gcloud](../../gcloud/SKILL.md).
- Wire [ci-cd](ci-cd/GUIDE.md), [arbitre.yaml](../templates/arbitre.yaml), [dependabot.yml](../templates/dependabot.yml), and [code-security](../../code-security/SKILL.md) on `Standard+`.

### 2. Validate locally and publish when authorized

- On Standard+ repos, run `arbitre update --apply` and `dprint config add ...`.
- Run `mise lock && mise run install && mise run all` and confirm zero template placeholders remain.
- Commit per [commit messages](../../git-delivery/SKILL.md#commit-messages), push, apply [repository](repository.md) metadata, and release `v0.1.0` per [release](../../git-delivery/references/release.md).

```bash
gh repo create <owner>/<slug> --private --source . --push
```

## Gotchas

- **Keep composed `AGENTS.md`**: Merge app rules into the stack template instead of overwriting with [project-setup](../../agent-harnesses/references/project-setup.md).
- **Private repos**: `<owner>/.github` skips private repos, so omit dead `Security` URLs without a local `SECURITY.md`.
- **No real secrets**: `.env.example` lists variable names only.
