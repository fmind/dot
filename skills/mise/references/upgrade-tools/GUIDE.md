---
name: upgrade-tools
description: "Upgrade one repo's mise tools, uv deps, Actions, images."
---

# Upgrade Tools

Upgrade a single repository's tools and dependencies to latest stable releases in dependency order, gating each layer.

[playbook](playbook.md) owns commands, and [mise](../../SKILL.md) owns pin rules.

## Workflow

### 1. Scope to one repository and separate audits

- Scope upgrades to one repository (default `.`) unless the user gives an explicit list, canonicalizing paths and worktrees and qualifying each repo independently.
- Keep disk and drift audits strictly read-only, inspecting declarations, locks, backends, and installed versions (including `.git`-less restored folders) without resolving or installing anything.

### 2. Require a green baseline

- Verify `mise run check` and `mise run test` pass before bumping any pin.
- Isolate dirty trees via [git-worktree](../../../git-delivery/references/git-worktree/GUIDE.md), and stop and report if the baseline is red.

```bash
mise run check && mise run test
```

### 3. Upgrade in layer order

- **mise tools**: Run `mise run upgrade` (or `mise run lock:tool TOOL...`) in `fmind/dot`, and use exact stable pins per [tool-versions.md](../tool-versions.md) elsewhere.
- **mise vulnerability audits**: On `mise 2026.12.3+`, check project tool CVEs with `mise audit --no-global` (`--format sarif` for code scanning), patch vulnerable pins via `mise upgrade --vulnerable --bump --pin --no-global --no-prune` (adding `--minimum-release-age 0d` only briefly for fresh CVEs), and re-lock with `mise lock`.
- **Python**: Bump `pyproject.toml` and `uv.lock` per [playbook.md](playbook.md).
- **Go**: Bump `go.mod` / `go.sum`, run `go fix -diff ./...`, and run `govulncheck` per [playbook.md](playbook.md).
- **Infra, images, CI, and formatters**: Upgrade OpenTofu providers, OCI base and fixture digests, GitHub Actions SHAs, and dprint plugins.
- Stop to diagnose on any failure, and restore prior pins if an upgrade cannot be qualified.

```bash
# on mise 2026.12.3+ to audit and patch vulnerable project pins:
mise audit --no-global
mise upgrade --vulnerable --bump --pin --no-global --no-prune && mise lock
```

### 4. Verify the final candidate thoroughly

- Pass `mise run all` (including `build`), audit Python lockfiles, and run `arbitre` when Actions SHAs change.
- Run live CLI and entrypoint smoke checks (`--version`, `--help`, and one representative command), and run `lefthook run pre-commit --all-files` only in an isolated snapshot if the source tree is dirty.

```bash
mise run all
# Python repos (add --preview-features audit-command if pyproject.toml omits [tool.uv] preview-features):
uv audit --locked
# when GitHub Actions SHAs changed:
arbitre --online=strict --strict-exit
```

### 5. Commit per ecosystem and report cleanup previews

- On commit requests, write `chore(deps): upgrade <ecosystem> to latest` with its lockfile (split `mise run upgrade` commits by lockfile) per [commit messages](../../../git-delivery/SKILL.md#commit-messages).
- Report old-to-new versions, held exceptions, gate results, and dry-run prune previews ([playbook.md](playbook.md)), since deleting installs requires separate authority.

## Gotchas

### Pins and lockfiles

- **Stable releases only**: Skip RCs, betas, and pre-releases, and keep `pyproject.toml` ranges distinct from exact `mise.toml` pins.
- **Keep lockfiles authoritative**: Commit `mise.lock`, `uv.lock`, and `.terraform.lock.hcl`, pin Actions by 40-hex SHA, and pin images by `@sha256:` digest.
- **Document held pins**: Keep inline comments explaining every below-latest hold (ABI limits, broken upstream assets) and re-verify on each pass.

### Breaking changes and successors

- **Isolate breaking majors**: `uv lock --upgrade` can cross majors within open constraints, so review lock diffs and split breaking migrations.
- **Check release notes and in-place successors**: Watch for behavior shifts (such as `betterleaks` 2.0 replacing `dir`/`[[allowlists]]`/`--verbose`/`--log-opts` with `fs`/Expr/`stdin --git-diff`/`--max-commits` and explicit `--config` per [betterleaks](../../../code-security/references/betterleaks.md)) and unarchived handoffs missed by `isArchived` and `mise registry` (`actionlint` -> `jactionlint` -> `arbitre`, `gitleaks` -> `betterleaks`).

## Documentation

- [mise upgrade](https://mise.jdx.dev/cli/upgrade.html)
- [mise releases](https://github.com/jdx/mise/releases)
- [uv upgrading](https://docs.astral.sh/uv/concepts/projects/sync/#upgrading-locked-package-versions)
- [uv releases](https://github.com/astral-sh/uv/releases)
- [OpenTofu lockfile](https://opentofu.org/docs/language/files/dependency-lock/)
- [OpenTofu releases](https://github.com/opentofu/opentofu/releases)
- [dprint update](https://dprint.dev/config/#updating-plugins-via-cli)
- [dprint releases](https://github.com/dprint/dprint/releases)
- Companion skills: [mise](../../SKILL.md), [dependabot](../../../github/references/dependabot.md), [full-review](../../../full-review/SKILL.md).
