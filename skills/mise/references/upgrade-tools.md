---
name: upgrade-tools
description: "Upgrade one repo's mise tools, deps, Actions, and images."
---

# Upgrade Tools

Upgrade one repository's tools and dependencies to latest stable releases in layer order, gating each layer.

[mise](../SKILL.md) and [tool-versions](tool-versions.md) own pin rules.

## Workflow

1. **Confirm green baseline**: Default to `.`, keep audits read-only, stop if `mise run check && mise run test` is red, and isolate dirty trees via [worktree](../../git-delivery/references/worktree.md).
2. **Upgrade in order**:
   - Upgrade mise tools and CVEs, Go or Python deps, OpenTofu providers, OCI digests, Actions SHAs, then `dprint` plugins.
   - Roll back any failed layer.
3. **Verify per ecosystem**: Pass `mise run all`, run `mise run vuln` and `arbitre --online=strict` (if Actions changed), and smoke-test `--version`/`--help`.
4. **Commit per ecosystem**: Commit `chore(deps): upgrade <ecosystem> to latest` with its lockfile.
5. **Report changes**: Include old-to-new versions, holds, and dry-run prune previews without deleting installs unasked.

## Gotchas

- **Stable releases only**: Skip RCs, betas, and pre-releases, documenting every below-latest hold inline.
- **Immutable pins**: Commit `mise.lock`, `uv.lock`, and `.terraform.lock.hcl`, pinning Actions by 40-hex SHA and images by `@sha256:` digest.
- **Breaking majors and successors**: Review changelogs for breaking majors and archived-tool successors before upgrading.

## mise (`mise.toml`, `mise.lock`)

- In locked repos, run `mise audit --no-global --json`, bump `mise.toml` pins, and re-lock.
- Align `.python-version` or `go.mod` when runtimes bump.
- On failures, restore `mise.toml`, `mise.lock`, and `.mise/locks/`.

```bash
mise audit --no-global --json
mise lock --yes <tool>@<version> && mise install
mise prune --dry-run
```

## Go, Python, OpenTofu & Images

```bash
# Go (bump go directive and mise.toml together, plus isolated tools/*.mod):
go get -u ./... && go get -modfile=tools/govulncheck.mod -u tool && go mod tidy && go fix -diff ./...
# Python (probe next CPython minor before bumping .python-version):
uv lock --upgrade --dry-run && uv lock --upgrade
UV_MALWARE_CHECK=1 uv sync --all-groups --locked  # see python/foundation#uv
# OpenTofu (add tofu providers lock for mirrors only):
tofu init -upgrade
# Containers (refresh tag + @sha256: digest on every FROM/COPY --from):
docker buildx imagetools inspect <image>:<tag>
```

## GitHub Actions, dprint & Agent Skills

- Resolve release tags to 40-hex SHAs (`owner/action@<sha> # vN.N.N`) and run `arbitre` per [ci-cd](../../github/references/ci-cd/GUIDE.md).
- Pass `--minimum-dependency-age P2D` to `dprint config update`, and re-vet vendor skills before updating per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md).

```bash
arbitre update --apply  # uses arbitre.yaml 7d cooldown, --min-age=0 only for urgent CVEs
dprint config update --minimum-dependency-age P2D --yes --recursive
```
