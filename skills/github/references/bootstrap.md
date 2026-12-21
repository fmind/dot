---
name: bootstrap
description: "Create a new repository: location, visibility, stack composition, shared layer, checks, and first push."
---

# Repository Bootstrap

Canonical owner of repository tiers and shared scaffolding. Stack skills add only stack files, and [full-review][fr] owns ongoing upkeep.

## Repository Tiers (Canonical Model)

Public repos inherit `CODE_OF_CONDUCT`, `CONTRIBUTING`, `SECURITY`, `PULL_REQUEST_TEMPLATE`, and `FUNDING` from `<owner>/.github` ([baseline][sb]). Start solo repos at the leanest tier that fits:

| **Tier**                 | **Typical repos**                  | **Local files & checks**                                                                     | **Opt-in layers**                                         |
| :----------------------- | :--------------------------------- | :------------------------------------------------------------------------------------------- | :-------------------------------------------------------- |
| **Lean / Solo**          | Scripts, private infra, small CLIs | Plain `README.md`, `LICENSE`, minimal `AGENTS.md`, lean `mise.toml` (`+betterleaks`)         | Omit `dprint`, `lefthook`, `SECURITY`, `docs/`            |
| **Standard / Published** | Public CLIs, libraries, services   | Full [repo-core.toml][rc], `ci` + `security` (+ `cd`), `dependabot`, [acceptance tests][acc] | Showcase `README.md`, GitHub Releases notes               |
| **Complex / Team**       | Multi-capability OSS, client apps  | Standard + local `SECURITY.md` (15–25L for custom trust scope)                               | Zensical [site][ds], `.agents/skills/`, `trivy`, `codeql` |

Opt-in gates:

- Add `.agents/skills/` on the 2nd workflow (group `> 8` under a collection).
- Add rare `docs/decisions/` via [adr-rfc][adr] for irreversible choices.
- Add `trivy` only for containers, IaC, or non-`uv` locks.
- Default apps, CLIs, APIs, and agents to black-box acceptance tests ([pytest-claims][acc], [go-claims][gacc], `tofu test`, Playwright, or dbt; skip tiny utilities).
- Protect CI, hook, and linter configs (`.github/`, `lefthook.yml`, `mise.toml`, `pyproject.toml`) via `CODEOWNERS` and branch protection on team repos.
- Add local community files only for external contributors or client rules.

## Workflow

### 1. Decide basics and compose stack layers

- Lock slug, owner, visibility (private by default), tier, purpose, and path.
- Copy stack `mise.toml` (full [repo-core.toml][rc] on `Standard+`), `.gitignore`, `.ignore`, and `AGENTS.md`, pinning tools via [mise][mise] and committing `mise.lock`.
- For mixed stacks, keep the primary `mise.toml` at root with `ci` and `security` (plus `cd` when publishing), using [ci-cd][ci] for personal vs client pins.

| Layer            | Guides & templates                                                                         | Pinned `mise.toml` tools                                  |
| :--------------- | :----------------------------------------------------------------------------------------- | :-------------------------------------------------------- |
| **Python / ML**  | [python][py] (`foundation`, `script`, `argparse`, web/UI), [mlops][ml]                     | `python`, `uv` (Ruff/ty/pytest in `uv.lock`)              |
| **Go**           | [go][go] (`foundation`, `cli`, `http-api`, `web-ui`, `testing`, `release`)                 | `go`, `golangci-lint`, `gotestsum` (plus `goreleaser`)    |
| **Agents / Web** | [agent-frameworks][af], [web-frontend][wf], [docs][docs] (`repository`, `site`, `adr-rfc`) | Stack tools and `zensical` in `uv` dev deps (`docs/site`) |
| **Cloud / IaC**  | [infra][infra] (`opentofu`, `docker`, `containerize`, `kubernetes`), [gcloud][gc]          | `opentofu`, `tflint`, `terraform-docs`, `trivy`           |
| **CI & sec**     | [ci-cd][ci], [dependabot][dep], [arbitre][ja], [code-security][cs], opt-in [SECURITY][sec] | Core tools (`shfmt`, `vale` as needed)                    |

### 2. Validate locally

- Run `mise run install && mise run all`, and qualify wheels and entry points for packages.
- Confirm `README.md` and `AGENTS.md` match the chosen tier and zero placeholders remain.

### 3. Publish when authorized

- Commit (`chore: initial commit`, [commit messages][cm]), push, apply baseline ([repository][repo]), and release `v0.1.0` ([release][rel]).

```bash
gh repo create <owner>/<slug> --private --source . --push
```

## Gotchas

- **Keep composed `AGENTS.md`**: Merge app rules into the stack template instead of overwriting with `project-setup`'s generic template.
- **Private repos**: `<owner>/.github` does not cover private repos, so omit dead `Security` URLs in `pyproject.toml` without a local `SECURITY.md`.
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
[ja]: ../templates/arbitre.yaml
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
