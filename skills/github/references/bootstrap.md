---
name: bootstrap
description: "Create a new repository: location, visibility, license, stack composition, ignore hygiene, and first push."
---

# Repository Bootstrap

Canonical owner of repository tiers, licensing, ignore hygiene, and shared scaffolding.

Stack skills add stack-specific files.

## Repository tiers (canonical model)

Public repos inherit community health files (`SECURITY.md`, code of conduct) from `<owner>/.github` per [repository](repository.md).

| Tier               | Typical repos                      | Local files and checks                                                                  | Opt-in layers                                              |
| :----------------- | :--------------------------------- | :-------------------------------------------------------------------------------------- | :--------------------------------------------------------- |
| **Lean / Solo**    | Scripts, private infra, small CLIs | `README.md`, `AGENTS.md`, `LICENSE`, lean `mise.toml`, `mise.lock`, `.betterleaks.toml` | Omit `dprint`, `lefthook`, `arbitre`, `docs/`              |
| **Standard**       | Public CLIs, libraries, services   | Standard `mise.toml`, `lefthook.yml`, `dprint.jsonc`, `lychee.toml`, `ci`, `security`   | `README.md`, plain `docs/*.md`, GitHub Releases            |
| **Complex / Team** | Multi-capability OSS, client apps  | Standard plus `CODEOWNERS` and branch protection on `.github/`, `mise.toml`, manifests  | [site](../../docs/references/site.md), `.agents/`, `trivy` |

### Licenses

- **Public code**: Copy [MIT](../templates/MIT) (`SPDX: MIT`), replacing `<year>` and `<holder>`.
- **Public prose / courses**: Use `CC-BY-4.0` unless the repo mixes executable code (then MIT).
- **Private / client repos**: Write a 1-line `All rights reserved` `LICENSE`, never expose client names publicly, and set `license = "LicenseRef-Proprietary"` in private Python `pyproject.toml` files.

### Opt-in gates

- **Agent files**: Include a lean `AGENTS.md` (50 lines max per [docs/repository](../../docs/references/repository.md#project-agentsmd)), and add `.agents/skills/` on the 2nd recurring workflow.
- **Docs**: Start with `README.md`, add plain `docs/*.md` and [adr-rfc](../../docs/references/adr-rfc.md) when earned, and reserve [site](../../docs/references/site.md) for hosted multi-page sites.
- **Scanners & protections**: Add `trivy` for containers, OpenTofu, or multi-ecosystem lockfiles, and protect `.github/`, `lefthook.yml`, `mise.toml`, `go.mod`, and `pyproject.toml` with `CODEOWNERS` and branch protection on team repos.

## Workflow

### 1. Compose stack layers

- Pick slug, owner, visibility (private default), tier, purpose, and path, keeping one root `mise.toml` with committed `mise.lock` per [mise](../../mise/SKILL.md).
- Pull stack files from [go](../../go/SKILL.md), [python](../../python/SKILL.md), [mlops](../../mlops/SKILL.md), [agent-frameworks](../../agent-frameworks/SKILL.md), [web-frontend](../../web-frontend/SKILL.md), [docs](../../docs/SKILL.md), [infra](../../infra/SKILL.md), or [gcloud](../../gcloud/SKILL.md).
- Wire [ci-cd](ci-cd.md), [arbitre.yaml](../templates/arbitre.yaml), [dependabot.yml](../templates/dependabot.yml), and [code-security](../../code-security/SKILL.md) on Standard+.

### 2. Validate locally and publish when authorized

- Lock and install tools first (`mise trust -y && mise lock && mise install`), then uncomment `[tool_config] locked = true`.
- On Standard+ repos, run `dprint config add ...`, `arbitre update --apply`, `mise run install` (or `lefthook install`), and `mise run all`, confirming zero template placeholders remain.
- Commit per [commit messages](../../git-delivery/SKILL.md#commit-messages), create and push the remote via `gh repo create --source . --push`, and apply [repository](repository.md) metadata (tag `v0.1.0` via [release](../../git-delivery/references/release.md) only when explicitly requested).

```bash
gh repo create <owner>/<slug> --private --source . --push
```

## Stack defaults & scale compass

Apply these defaults on greenfield solo repos while always honoring existing or client-mandated stacks:

- **Backend stack priority**: Default to static Go (`CGO_ENABLED=0`, stdlib), pick Python (`uv`, PEP 723) for ML, data, or Python-only ecosystems, and keep POSIX `sh`/Bash glue under ~100 lines.
- **Frontend stack priority**: Use vanilla HTML/CSS/JS (with standalone Tailwind if needed) for browser UIs, falling back to `biome` + Node only when TypeScript is required.
- **Solo scale compass**: Favor SRE simplicity, safe primitives, fakes, and Cloud Run with IAP/WIF, skipping Bazel, monorepos, gRPC everywhere, GKE, Spanner, and Apigee by default.
- **Fleet sync**: For personal multi-repo baseline alignment, use [workstation/alignment](../../workstation/references/alignment.md).

## Ignore hygiene & gotchas

- **Layer ignore files cleanly**: Keep personal OS/editor noise in `~/.config/git/ignore` and secret/state guards (`.env`, `fnox.local.toml`, `*.tfstate`, `*.pem`, `.terraform/`) in repo `.gitignore`.
- **Audit ignored paths**: Confirm zero newly ignored tracked files (`git ls-files -ci --exclude-standard`) and inspect hidden/ignored paths with `rg --no-config -uuu` or `fd -HI` (`fd -H` still filters ignores).
- **Ruff and ty read `.ignore`**: Scope `.ignore` to tracked search noise (locks, generated `*_templ.go`, vendored assets) and never hide Python tests or fixtures.
- **Keep composed `AGENTS.md`**: Merge app rules into the stack template instead of overwriting with [project-setup](../../agent-harnesses/references/project-setup.md), omit dead `Security` URLs on private repos without a local `SECURITY.md`, and keep `.env.example` to variable names only.
