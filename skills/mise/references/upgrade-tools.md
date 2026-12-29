---
name: upgrade-tools
description: "Upgrade one repo's mise tools, uv deps, Actions, images."
---

# Upgrade Tools

Upgrade one repository's tools and dependencies to latest stable releases in layer order, gating each layer.

[mise](../SKILL.md) and [tool-versions](tool-versions.md) own pin rules.

## Workflow

1. **Confirm green baseline**: Default to `.`, keep audits read-only, stop if `mise run check && mise run test` is red, and isolate dirty trees via [worktree](../../git-delivery/references/worktree.md).
2. **Upgrade in order**: Upgrade mise tools and CVEs, Python, Go, OpenTofu, OCI digests, Actions SHAs, then `dprint` plugins, rolling back any failed layer.
3. **Verify per ecosystem**: Pass `mise run all`, run `uv audit --locked` and `arbitre --online=strict` (if Actions changed), and smoke-test `--version`/`--help`.
4. **Commit per ecosystem**: Commit `chore(deps): upgrade <ecosystem> to latest` with its lockfile.
5. **Report changes**: Include old-to-new versions, holds, and dry-run prune previews without deleting installs unasked.

## Gotchas

- **Stable releases only**: Skip RCs, betas, and pre-releases, documenting every below-latest hold inline.
- **Immutable pins**: Commit `mise.lock`, `uv.lock`, and `.terraform.lock.hcl`, pinning Actions by 40-hex SHA and images by `@sha256:` digest.
- **Breaking majors**: Watch major migrations like `betterleaks` per [betterleaks](../../code-security/references/betterleaks.md).
- **Tool successors**: Track unarchived handoffs (`actionlint` -> `jactionlint` -> `arbitre`, and `gitleaks` -> `betterleaks`).

## mise (`mise.toml`, `mise.lock`)

- In `fmind/dot`, run `mise run upgrade`.
- In pinned repos (`locked = true`), run `dot tool mise upgrade` outside `mise.toml` before `mise run upgrade` (`--exclude`, `--dry-run`, `--json`).
- Roll back failed installs with `git checkout -- mise.toml mise.lock`, and align `.python-version` and CI pins with `mise.toml`.
- Managed workstations enable `self_update.auto = true` (weekly, 48h cooldown).
- Raise `min_version` only for required features or CVEs across `install.sh`, `mise.toml`, workflows, and templates together in `fmind/dot`.

```bash
dot tool mise upgrade
dot tool mise upgrade --dry-run --json
dot tool mise upgrade --exclude <tool>
# standalone fallback (or urgent CVE with --minimum-release-age 0d):
mise audit --no-global --json
mise lock --yes <tool>@<version> && mise install
mise prune --dry-run
```

## Python, Go, OpenTofu & Images

```bash
# Python (probe next CPython minor before bumping .python-version):
uv lock --upgrade --dry-run && uv lock --upgrade
UV_MALWARE_CHECK=1 uv sync --all-groups --locked  # see python/foundation#uv for preview flags
# Go (bump go directive and mise.toml together, plus isolated tools/*.mod):
go get -u ./... && go get -modfile=tools/govulncheck.mod -u tool && go mod tidy && go fix -diff ./...
# OpenTofu (add tofu providers lock for mirrors only):
tofu init -upgrade
# Containers (refresh tag + @sha256: digest on every FROM/COPY --from):
trivy --config trivy.yaml image --scanners vuln,secret --skip-dirs '' --ignorefile /dev/null --input <image.tar>
```

## GitHub Actions, dprint & Agent Skills

- Resolve release tags to 40-hex SHAs (`owner/action@<sha> # vN.N.N`) and run `arbitre` per [ci-cd](../../github/references/ci-cd/GUIDE.md).
- Pass `--minimum-dependency-age P2D` to `dprint config update`, and re-vet vendor skills before updating per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md).

```bash
arbitre update --apply  # uses arbitre.yaml 7d cooldown, --min-age=0 only for urgent CVEs
dprint config update --minimum-dependency-age P2D --yes --recursive
DISABLE_TELEMETRY=1 npx --yes skills@<version> update -p -y
```

## Installed mise tools (npm and pypi)

- Filter `mise ls --json --installed` to `active` entries and report missing locks or skipped packages (send only names and versions externally).

```bash
trivy --config <reviewed-policy.yaml> fs --skip-dirs '' --ignorefile /dev/null --scanners vuln --severity UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL --ignore-unfixed=false --file-patterns 'pnpm:aube-lock\.yaml' <install-dir>
uvx --no-build --from 'pip-audit==<version>' pip-audit --path <install>/.mise-uv/.venv/lib/python3.*/site-packages
```
