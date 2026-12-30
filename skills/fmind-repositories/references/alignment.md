# Fleet Tooling Alignment

Run this checklist from an agent session across `~/fmind/*` and `~/brain/*` without adding `dot` dependencies to other repos.

Sync canonical file shapes from their owning templates rather than repeating defaults here.

## `mise.toml` and `lefthook.yml`

- Sync tasks and hooks to the matching stack starter in [mise](../../mise/SKILL.md) and [lefthook.yml](../../git-delivery/templates/lefthook.yml) with its [stack formatter deltas](../../git-delivery/references/lefthook.md#stack-formatter-deltas).
- Keep `[tasks.upgrade]` `dot`-free, upgrading mise pins via [upgrade-tools](../../mise/references/upgrade-tools.md).
- Sync [lychee.toml](../../mise/templates/lychee.toml) for link-checker defaults and repo exclusions instead of repeating inline flags.
- Keep custom brain `settings/git-hooks/*` checks intact after the staged `format` group in `lefthook.yml`.

## `.github/`

- Sync workflows and linter config to [ci-cd](../../github/references/ci-cd/GUIDE.md) and [arbitre.yaml](../../github/templates/arbitre.yaml).
- Stagger Monday `security.yml` cron minutes across repos so online audits do not spike **GitHub API**, `lychee`, or `arbitre` limits together.
- Narrow `security.yml` `install_args` to `--locked -- <subset>` per [security.yml](../../github/templates/workflows/security.yml).
- Add a `docker` ecosystem entry to `.github/dependabot.yml` per [dependabot](../../github/references/dependabot.md) when a repo ships a `Dockerfile`.

## Security and lint

- Follow Go's 3-tier tool isolation rule per [go/foundation](../../go/references/foundation/GUIDE.md#module-and-task-hygiene).
- Sync `.golangci.yml` to [golangci.yml](../../go/templates/golangci.yml), `trivy.yaml` to [trivy.yaml](../../code-security/templates/trivy.yaml), and `.betterleaks.toml` (or `settings/betterleaks.toml` in brains) to [betterleaks.toml](../../code-security/templates/betterleaks.toml).
- Preserve `gomoddirectives` `replace-local: true` with `replace-allow-list` in `.golangci.yml` only in repos using local `go.mod` replacements.
- Keep `dprint.jsonc` on `excludes` and preserve `!claims/CONTEXT.md` where hand-written context specs live.

## Prose and spelling

- Copy `~/.config/vale/styles/Fmind/` into `.vale/styles/Fmind/` for offline CI, keeping `vale test --coverage` owned solely by `fmind/dot`.
- Add `claims/` skips and `[**/claims/CONTEXT.md]` re-enable in `.vale.ini` when `claims/` exists.
- Scope `vale` and `typos` ([typos.toml](../../mise/templates/typos.toml)) by audience, not visibility: enable both on repos with human-facing copy, and exempt internal infra repos and local `~/brain/*`.
- Keep a `dot`-free `AGENTS.md` in every repo under 50 lines using the layout in [docs/repository](../../docs/references/repository/GUIDE.md#project-agentsmd).
