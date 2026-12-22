---
name: upgrade-tools
description: "Upgrade one repo's mise tools, uv deps, Actions, images."
---

# Upgrade Tools

Upgrade one repository's tools and dependencies to latest stable releases in dependency order, gating each layer.

[playbook](playbook.md) owns commands, and [mise](../../SKILL.md) owns pin rules.

## Workflow

### 1. Scope to one repository and separate audits

- Default to `.` unless given an explicit list, canonicalizing paths and qualifying each repo independently.
- Keep disk and drift audits read-only without resolving or installing anything.

### 2. Require a green baseline

- Verify `mise run check` and `mise run test` pass before bumping any pin, stopping if the baseline is red.
- Isolate dirty trees via [git-worktree](../../../git-delivery/references/git-worktree.md).

```bash
mise run check && mise run test
```

### 3. Upgrade in layer order

- **mise tools and CVEs**: Run `mise run upgrade` in `fmind/dot`, pin exact versions per [tool-versions.md](../tool-versions.md) elsewhere, and audit tool CVEs with `mise audit` per [playbook.md](playbook.md).
- **Python**: Bump `pyproject.toml` and `uv.lock` per [playbook.md](playbook.md).
- **Go**: Bump `go.mod` and `go.sum`, run `go fix -diff ./...`, and run `govulncheck` per [playbook.md](playbook.md).
- **Infra, images, CI, and formatters**: Upgrade OpenTofu providers, OCI digests, GitHub Actions SHAs, and dprint plugins.
- Stop to diagnose any failure, restoring prior pins if an upgrade cannot be qualified.

### 4. Verify the final candidate thoroughly

- Pass `mise run all`, audit Python lockfiles, and run `arbitre` when Actions SHAs change.
- Run live CLI smoke checks (`--version`, `--help`, and one command), running `lefthook run pre-commit --all-files` only in an isolated snapshot on dirty trees.

```bash
mise run all
# Python repos:
uv audit --locked
# when GitHub Actions SHAs changed:
arbitre --online=strict --strict-exit
```

### 5. Commit per ecosystem and report cleanup previews

- Commit each ecosystem separately as `chore(deps): upgrade <ecosystem> to latest` with its lockfile per [commit messages](../../../git-delivery/SKILL.md#commit-messages).
- Report old-to-new versions, holds, gate results, and dry-run prune previews from [playbook.md](playbook.md) without deleting installs unasked.

## Gotchas

### Pins and lockfiles

- **Stable releases only**: Skip RCs, betas, and pre-releases, and keep `pyproject.toml` ranges distinct from exact `mise.toml` pins.
- **Keep lockfiles authoritative**: Commit `mise.lock`, `uv.lock`, and `.terraform.lock.hcl`, pin Actions by 40-hex SHA, and pin images by `@sha256:` digest.
- **Document held pins**: Keep inline comments explaining every below-latest hold and re-verify on each pass.

### Breaking changes and successors

- **Isolate breaking majors**: `uv lock --upgrade` can cross majors within open constraints, so review lock diffs and split migrations.
- **Check release notes and successors**: Watch for breaking migrations like `betterleaks` 2.0 per [betterleaks](../../../code-security/references/betterleaks.md) and unarchived handoffs missed by `isArchived` (`actionlint` -> `jactionlint` -> `arbitre`, `gitleaks` -> `betterleaks`).

## Documentation

- [mise upgrade](https://mise.jdx.dev/cli/upgrade.html)
- [mise releases](https://github.com/jdx/mise/releases)
- [uv upgrading](https://docs.astral.sh/uv/concepts/projects/sync/#upgrading-locked-package-versions)
- [uv releases](https://github.com/astral-sh/uv/releases)
- [OpenTofu lockfile](https://opentofu.org/docs/language/files/dependency-lock/)
- [OpenTofu releases](https://github.com/opentofu/opentofu/releases)
- [dprint update](https://dprint.dev/config/#updating-plugins-via-cli)
- [dprint releases](https://github.com/dprint/dprint/releases)
- [mise](../../SKILL.md)
- [dependabot](../../../github/references/dependabot.md)
- [full-review](../../../full-review/SKILL.md)
