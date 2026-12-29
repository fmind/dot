# Fleet Tooling Alignment

Run this checklist from an agent session across `~/fmind/*` and `~/brain/*`.

Keep fleet alignment in this skill instead of adding `dot` dependencies to other repos' `mise.toml` files.

## `mise.toml`

- Keep `# :schema https://mise.jdx.dev/schema/mise.json` at line 1 and `disable_backends = ["asdf"]` under `[settings]`.
- Keep `[tools]` pinned to exact versions.
- Add `os = ["linux", "macos"]` only on dev-only linters in repos whose `lockfile_platforms` includes `windows-x64`.
- Keep `[tasks.upgrade]` free of `dot` dependencies (`go get`, `uv sync`, `arbitre update --apply`, `dprint config update`), upgrading mise pins via [upgrade-tools](../../mise/references/upgrade-tools.md).
- Keep `[tasks.all]` parallel via `depends` without double-running tests.
- Keep `test` and `coverage` separate only when `coverage` skips `claims/` verification.
- Keep `dot tool go covcheck` workstation-only for `~/brain/*`, and use portable `tools/covcheck` or `go tool uai covcheck --claims` in standalone and public Go repos.
- Pin `hadolint` and run `hadolint Dockerfile` in `[tasks.check]` when a repo ships a `Dockerfile`.
- Move link-checker exclusions into a versioned `lychee.toml` once inline flags grow repetitive.
- Name the vulnerability task `vuln` (never `check:vuln`) and check subtasks `check:*`.
- Include `[tasks.secure]` with `mise audit --no-global`.

## `lefthook.yml`

- Use `# yaml-language-server: $schema=https://www.schemastore.org/lefthook.json` and `glob_matcher: doublestar`.
- Structure `pre-commit` with parallel `format` and `check` groups.
- Nest `piped: true` when two formatter jobs share one glob (such as `ruff` imports then format).
- Run `betterleaks fs --config .betterleaks.toml -l warn --redact=100 --no-banner -- {staged_files}` directly instead of wrapping it in `mise run`.
- Set `piped: true` on `pre-push` so `mise run check` gates `mise run test`.
- Keep custom brain `settings/git-hooks/*` checks intact after the staged `format` group.

## `.github/`

- Use `www.schemastore.org` schema headers on `dependabot.yml` and every workflow under `.github/workflows/*.yml`.
- Keep `.github/arbitre.yaml` aligned with [arbitre.yaml](../../github/templates/arbitre.yaml) (`action-release-cooldown: warn` and `shellcheck.enable`).
- Stagger Monday `security.yml` cron minutes across repos so online audits do not spike **GitHub API**, `lychee`, or `arbitre` limits together.
- Set `MISE_LOCKED_VERIFY_PROVENANCE: "1"` in `security.yml` and narrow `install_args` to `--locked -- <subset>`.
- Pass `--include=history,merges,commit-messages,tag-messages` to `betterleaks git`.
- Add the `docker` ecosystem (monthly, 7-day cooldown, `open-pull-requests-limit: 1`, grouped `*`) to `.github/dependabot.yml` when a repo ships a `Dockerfile`.

## Security and lint

- Follow the 3-tier Go tool rule: precompiled CLIs in `mise.toml`, heavy or unimported tools in `tools/<tool>.mod`, and root `tool` only for shared modules.
- Sync `.golangci.yml` to [golangci.yml](../../go/references/foundation/templates/golangci.yml).
- Preserve `replace-local: true` with `replace-allow-list` only in repos using local `go.mod` replacements.
- Sync `trivy.yaml` to [trivy.yaml](../../code-security/references/trivy/templates/trivy.yaml) with `timeout: 15m`, `pkg.include-dev-deps: true`, and `ignore-unfixed: true`.
- Map `pnpm:aube-lock\.yaml` and `gomod:tools/.*\.mod$` under `scan.file-patterns` in `trivy.yaml`.
- Set `scan.scanners` to `[license, misconfig, vuln]` in `trivy.yaml`.
- Keep `.betterleaks.toml` (or `settings/betterleaks.toml` in brains) aligned with [betterleaks.toml](../../code-security/templates/betterleaks.toml).
- Use a guarded working-tree `prefilter` in Betterleaks configs that never skips Git history.
- Keep `dprint.jsonc` on `excludes` rather than brittle manual `includes` allowlists.
- Preserve `!claims/CONTEXT.md` where hand-written context specs live.

## Prose and spelling

- Copy `~/.config/vale/styles/Fmind/` (source `dot_config/vale/styles/Fmind/` in `fmind/dot`) into `.vale/styles/Fmind/` for offline CI, without running `vale test`.
- Keep `Fmind` rule tests (`vale test --coverage`) owned solely by `fmind/dot` (`dot/tests/workstation/testdata/vale_fmind.test.yml`).
- Pair `.vale.ini` with `.vale/styles/Fmind/` using the standard vendor, build, and agent-scratch skip block.
- Add `claims/` skips and `[**/claims/CONTEXT.md]` re-enable when `claims/` exists.
- Add `.typos.toml` with `ignore-hidden = false`, `extend-exclude = [".git/**"]`, `locale = "en-us"`, and `arbitre = "arbitre"`.
- Extend `.typos.toml` only for genuine code tokens or intentional non-English words.
- Scope `vale` and `typos` by audience, not visibility: enable both on repos with human-facing copy (including `pub`, `uai`, `data-gouv-fr-uai`, and `fmind-ai`).
- Exempt internal infra repos (`dns`, `infra`, `elec`) and local `~/brain/*`.
