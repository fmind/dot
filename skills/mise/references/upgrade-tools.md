---
name: upgrade-tools
description: "Upgrade one repo's mise tools, deps, Actions, and images."
---

# Upgrade Tools

Upgrade one repository's tools and dependencies to latest stable releases in layer order, gating each layer.

[mise](../SKILL.md) owns pin rules.

## Workflow

1. **Confirm green baseline**: Default to `.`, keep audits read-only, stop if `mise run check && mise run test` is red, and isolate dirty trees via [worktree](../../git-delivery/references/worktree.md).
1. **Upgrade in order**:
   - Upgrade mise tools and CVEs, Go or Python deps, OpenTofu providers, OCI digests, Actions SHAs, then `dprint` plugins.
   - Roll back any failed layer.
1. **Verify per ecosystem**: Pass `mise run all`, run `mise run vuln` and `arbitre --online=strict` (if Actions changed), and smoke-test `--version`/`--help`.
1. **Commit when requested**: If committing is in scope, commit `chore(deps): upgrade <ecosystem> to latest` with its lockfile.
1. **Report changes**: Include old-to-new versions, holds, and dry-run prune previews without deleting installs unasked.

## mise (`mise.toml`, `mise.lock`)

- In locked repos, inspect `mise audit --no-global --json` (advisory, since unfixable advisories exit `1` without an ignore flag) and run `mise lock --bump --yes && mise install` to bump `"latest"`/range selectors while honoring `minimum_release_age = "2d"`.
- Reserve `mise lock --yes <tool>@<version>` for explicit holds or urgent CVE pins (exact versions bypass `minimum_release_age`).
- Align `.python-version` or `go.mod` when runtimes bump, and restore `mise.toml`, `mise.lock`, and `.mise/locks/` on failures.

```bash
mise audit --no-global --json
mise lock --bump --yes && mise install
mise prune --dry-run
```

## Go, Python, OpenTofu & images

```bash
# Go (bump go directive and mise.toml together):
go get -u ./... && go mod tidy
# Optional root go.mod tool directives and isolated tool modules (when present) plus standalone modernizer preview:
go get -u tool
go get -modfile=tools/govulncheck.mod -u tool
go fix -diff ./...
# Python (inspect dry-run before applying, probing next CPython minor before bumping .python-version):
uv lock --upgrade --dry-run
uv lock --upgrade
UV_MALWARE_CHECK=1 uv sync --all-groups --locked  # see python/foundation#uv
# OpenTofu (add tofu providers lock for mirrors only):
tofu init -upgrade
# Containers (refresh tag + @sha256: digest on every FROM/COPY --from):
docker buildx imagetools inspect <image>:<tag>
```

## GitHub Actions, dprint & agent skills

- Resolve release tags to 40-hex SHAs (`owner/action@<sha> # vN.N.N`), bump any pinned `jdx/mise-action` `version:` inputs alongside `mise.lock`, and run `arbitre` per [ci-cd](../../github/references/ci-cd.md).
- When using `--min-age=0` for an urgent CVE, add a temporary `ignores:` entry with `expires:` in `.github/arbitre.yaml` so `arbitre --online=strict` stays green during the 7d cooldown.
- Pass `--minimum-dependency-age P2D` to `dprint config update`, and re-vet vendor skills before updating per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md).

```bash
arbitre update --apply  # uses arbitre.yaml 7d cooldown, --min-age=0 only for urgent CVEs
dprint config update --minimum-dependency-age P2D --yes --recursive
```

## Gotchas

- **Stable releases only**: Skip RCs, betas, and pre-releases, documenting every below-latest hold inline.
- **Immutable pins**: Commit `mise.lock`, `uv.lock`, and `.terraform.lock.hcl`, pinning Actions by 40-hex SHA and images by `@sha256:` digest.
- **Breaking majors and successors**: Review changelogs for breaking majors and archived-tool successors before upgrading.
