---
name: upgrade-tools
description: "Upgrade one repo's mise tools, uv deps, Actions, images."
---

# Upgrade Tools

Upgrade one repository's tools and dependencies to latest stable releases in dependency order, gating each layer.

[playbook](playbook.md) owns commands, and [mise](../../SKILL.md) owns pin rules.

## Workflow

### 1. Scope and confirm green baseline

- Default to `.`, keep disk and drift audits read-only, and stop if `mise run check && mise run test` is red.
- Isolate dirty trees via [git-worktree](../../../git-delivery/references/git-worktree.md).

### 2. Upgrade in layer order

- **Order**: mise tools and CVEs, Python, Go, then OpenTofu, OCI digests, GitHub Actions SHAs, and `dprint` plugins per [playbook.md](playbook.md).
- Restore prior pins if any layer cannot be qualified.

### 3. Verify and commit per ecosystem

- Pass `mise run all`, run `uv audit --locked` (Python) and `arbitre --online=strict --strict-exit` (if Actions changed), plus `--version`/`--help` smoke checks.
- Commit each ecosystem separately as `chore(deps): upgrade <ecosystem> to latest` with its lockfile per [commit messages](../../../git-delivery/SKILL.md#commit-messages).
- Report old-to-new versions, holds, and dry-run prune previews without deleting installs unasked.

## Gotchas

- **Stable releases only**: Skip RCs, betas, and pre-releases, documenting every below-latest hold inline.
- **Lockfiles and immutable pins**: Commit `mise.lock`, `uv.lock`, and `.terraform.lock.hcl`, pin Actions by 40-hex SHA, and pin images by `@sha256:` digest.
- **Breaking majors and successors**: Watch for migrations like `betterleaks` 2.0 per [betterleaks](../../../code-security/references/betterleaks.md) and unarchived handoffs (`actionlint` -> `jactionlint` -> `arbitre`, `gitleaks` -> `betterleaks`).

## Documentation

- [mise upgrade](https://mise.jdx.dev/cli/upgrade.html)
- [uv upgrading](https://docs.astral.sh/uv/concepts/projects/sync/#upgrading-locked-package-versions)
- [OpenTofu lockfile](https://opentofu.org/docs/language/files/dependency-lock/)
- [dependabot](../../../github/references/dependabot.md)
- [full-review](../../../full-review/SKILL.md)
