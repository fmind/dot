# Upgrade Playbook

Per-ecosystem commands for [upgrade-tools](GUIDE.md): bump, re-lock, pass `mise run check` and `mise run test`, then advance.

## mise (`mise.toml`, `mise.lock`)

- In `fmind/dot`, run `mise run upgrade` (elsewhere, preview `mise outdated --bump --no-global` and upgrade with `--no-prune` to keep old installs past the 24h `upgrade.prune_after` default).
- Pass `--exclude <tool>` for holds, align `.python-version` and CI pins with `mise.toml`, and recreate `.venv` instead of repointing symlinks.

```bash
# project repos:
mise outdated --bump --no-global
mise upgrade --bump --pin --no-global --no-prune && mise lock
# vulnerability audit and patch (add --minimum-release-age 0d briefly for fresh CVEs):
mise audit --no-global
mise upgrade --vulnerable --bump --pin --no-global --no-prune && mise lock
# preview unreferenced installs:
mise ls --all-sources
mise prune --dry-run
```

## Python (`pyproject.toml`, `uv.lock`)

- Run `mise run upgrade` for a single-step upgrade (`UV_MALWARE_CHECK=1 uv sync --all-groups --upgrade`), or preview bumps with `uv lock`.
- Raise `requires-python` or floors only when needed, keeping `0.x` packages range-bounded.
- Before moving Python pins, probe a final release of the next minor without upper caps per [python/foundation](../../../python/references/foundation/GUIDE.md).

```bash
uv lock --upgrade --dry-run
uv lock --upgrade
uv lock --upgrade-package <pkg>
uv sync --all-groups --locked  # see python/foundation#uv for preview flags if omitted
# probe next CPython minor before updating .python-version, mise.toml, and CI:
uv run --isolated --locked --no-build --python <next-minor> pytest -q -m "not integration"
```

## Go (`go.mod`, `go.sum`)

- Bump the `go` directive and `mise.toml` pin together on Go minor upgrades, then run `mise run all` and `mise run vuln` per [go/foundation](../../../go/references/foundation/GUIDE.md).

```bash
go get -u ./...
go get -u tool
go mod tidy
go fix -diff ./...
```

## OpenTofu (`.terraform.lock.hcl`)

- Validate with `tofu validate`, `tflint`, and `trivy config` per [infra/opentofu](../../../infra/references/opentofu/GUIDE.md).

```bash
tofu init -upgrade
tofu providers lock -platform=linux_amd64 -platform=darwin_arm64   # mirrors or non-OpenTofu registries
```

## Container images (`Dockerfile`)

- Refresh tag and multi-platform index `@sha256:` digest on every `FROM`, `COPY --from=<image>`, and test fixture image, then rebuild via `build:image` and scan per [containerize](../../../infra/references/containerize/GUIDE.md).

```bash
trivy --config trivy.yaml image --scanners vuln,secret --skip-dirs '' --input <image.tar>
```

## GitHub Actions (`.github/workflows/*.yml`)

- Resolve release tags to 40-hex commit SHAs (`owner/action@<sha> # vN.N.N`) and run `arbitre` per [ci-cd](../../../github/references/ci-cd/GUIDE.md).
- [dependabot](../../../github/references/dependabot.md) refreshes Actions monthly with a 7-day cooldown, while `arbitre update` handles on-demand bumps.
- Raising the tested `mise` floor in `fmind/dot` requires updating `install.sh`, `mise.toml`, and skill templates together (verified by `dot/tests/workstation/bootstrap_test.go`). `setup-mise` reads `min_version` automatically.
- Managed workstations enable `self_update.auto = true` (weekly, 48h cooldown, signature-verified) and `disable_update_warning = true`. Only raise `min_version` for required features or CVEs, and run `mise self-update <version>` for an exact target.

```bash
arbitre update --min-age=0 --freeze --apply
```

## dprint (`dprint.jsonc`)

- Pass the project's cooldown flag (such as `--minimum-dependency-age P2D`) when configured, bound remote plugins via `DPRINT_AUTO_INSTALL` and `DPRINT_ALLOWED_HOSTS`, then run `dprint check` per [dprint](../dprint.md).

```bash
dprint config update --minimum-dependency-age P2D --yes --recursive
```

## Agent skills

- Update project-scoped vendor skills only in a clean snapshot followed by review per [vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md).

```bash
DISABLE_TELEMETRY=1 npx --yes skills@<version> update -p -y
```

## Installed mise tools (npm and pypi)

- Filter `mise ls --json --installed` to `active` entries and inspect each install path in place without resolving replacement graphs.
- List tool, version, vulnerable package, chain, advisory, and fixed versions, treating missing locks, skipped packages, or advisory errors as coverage gaps.
- Send only package names and versions externally.

```bash
# npm tools (confirm a pnpm target appears):
trivy --config <reviewed-policy.yaml> fs --skip-dirs '' --ignorefile '' --scanners vuln --severity UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL --ignore-unfixed=false --file-patterns 'pnpm:aube-lock\.yaml' <install-dir>
# pypi tools (prefer a project-locked dev env when available):
uvx --no-build --from 'pip-audit==<version>' pip-audit --path <install>/.mise-uv/.venv/lib/python3.*/site-packages
```
