---
name: alignment
description: "Align personal fmind repositories with shared mise, Lefthook, CI, security, and prose baselines."
---

# Fleet Tooling Alignment

Run this checklist from an agent session across `~/fmind/*` without adding `dot` dependencies to other repos.

Sync canonical file shapes from their owning templates rather than repeating defaults here.

## `mise.toml` and `lefthook.yml`

- Sync tasks and hooks to the matching stack starter in [mise](../../mise/SKILL.md) and [lefthook.yml](../../git-delivery/templates/lefthook.yml) with its [stack formatter deltas](../../git-delivery/references/lefthook.md#stack-formatter-deltas).
- Keep `[tasks.upgrade]` `dot`-free, upgrading mise pins via [upgrade-tools](../../mise/references/upgrade-tools.md).
- Sync [lychee.toml](../../mise/templates/lychee.toml) for link-checker defaults and repo exclusions instead of repeating inline flags.

## `.github/`

- Sync workflows and linter config to [ci-cd](../../github/references/ci-cd.md) and [arbitre.yaml](../../github/templates/arbitre.yaml).
- Stagger Monday `security.yml` cron minutes across repos so online audits do not spike **GitHub API**, `lychee`, or `arbitre` limits together.
- Narrow `security.yml` `install_args` to `--locked -- <subset>` per [security.yml](../../github/templates/workflows/security.yml).
- Add a `docker` ecosystem entry to `.github/dependabot.yml` per [dependabot](../../github/references/dependabot.md) when a repo ships a `Dockerfile`.

## Security and lint

- Follow Go's 3-tier tool isolation rule per [go/foundation](../../go/references/foundation.md#module-and-task-hygiene).
- Sync `.golangci.yml` to [golangci.yml](../../go/templates/golangci.yml), `trivy.yaml` to [trivy.yaml](../../code-security/templates/trivy.yaml), and `.betterleaks.toml` to [betterleaks.toml](../../code-security/templates/betterleaks.toml).
- Preserve `gomoddirectives` `replace-local: true` with `replace-allow-list` in `.golangci.yml` only in repos using local `go.mod` replacements.
- Keep `dprint.jsonc` on `excludes` (adding `"**/claims/**"` and `"!**/claims/CONTEXT.md"` where claims live so generated reports stay untouched across root or nested modules while hand-written `claims/CONTEXT.md` stays formatted).

## Prose and spelling

- Keep custom `Fmind` Vale styles, global `~/.config/vale/.vale.ini`, and `vale test --coverage` owned solely by `fmind/dot` without copying `.vale/` or pinning `vale` in downstream repos (optional repo `.vale.ini` overrides take priority when running plain `vale`).
- Scope `typos` ([typos.toml](../../mise/templates/typos.toml)) by audience, not visibility: enable it on repos with human-facing copy.
- Keep a `dot`-free `AGENTS.md` in every repo under 50 lines using the layout in [docs/repository](../../docs/references/repository.md#project-agentsmd).
