# Upgrade Playbook

Per-ecosystem commands for [upgrade-tools](GUIDE.md): bump, re-lock, pass `mise run check` and `mise run test`, then advance.

## mise (`mise.toml`, `mise.lock`)

1. **Bump project tools**:
   - Run `mise run upgrade` in `fmind/dot`; elsewhere, preview `mise outdated --bump --no-global`, then run `mise upgrade --bump --pin --no-global --no-prune` and `mise lock`.
   - Pass `--exclude <tool>` for holds; `--no-prune` keeps old installs past `upgrade.prune_after`'s 24h default while venvs migrate.
1. **Sync runtime files**: align `.python-version` and CI pins with `mise.toml` (preserving intentional test matrices), and recreate `.venv` cleanly rather than repointing Python minor symlinks.

Preview unreferenced installs afterwards (external venv symlinks or running processes may still reference untracked installs):

```bash
mise ls --all-sources
mise prune --dry-run
```

## Python (`pyproject.toml`, `uv.lock`)

Run `mise run upgrade` for a single-step Python-only upgrade (`UV_MALWARE_CHECK=1 uv sync --all-groups --upgrade`), or preview major bumps first with `uv lock`:

```sh
uv lock --upgrade --dry-run       # preview version bumps (including majors)
uv lock --upgrade                 # bump all locked packages within constraints
uv lock --upgrade-package <pkg>   # bump one package
UV_MALWARE_CHECK=1 uv sync --all-groups --locked  # add --preview-features malware-check if [tool.uv] omits it
```

Raise `requires-python` or dependency floors manually only when new features are needed, and keep `0.x` packages range-bounded.

- **Probe new CPython minors before moving pins**: drop any `requires-python` upper cap, run `uv lock`, and test `uv run --isolated --locked --no-build --python <next-minor> pytest -q -m "not integration"` on a final release before updating `.python-version`, `mise.toml`, and CI ([python/foundation](../../../python/references/foundation/GUIDE.md)).

## Go (`go.mod`, `go.sum`)

```sh
go get -u ./...
go get -u tool
go mod tidy
go fix -diff ./...
```

Bump the `go` directive and `mise.toml` pin together when moving Go minors, then validate with `mise run all` and `mise run check:vuln` ([go/foundation](../../../go/references/foundation/GUIDE.md)).

## OpenTofu (`.terraform.lock.hcl`)

```sh
tofu init -upgrade
tofu providers lock -platform=linux_amd64 -platform=darwin_arm64   # only for mirrors or non-OpenTofu registries
```

Validate with `tofu validate`, `tflint`, and `trivy config` ([infra/opentofu](../../../infra/references/opentofu/GUIDE.md)).

## Container images (`Dockerfile`)

Refresh tag + multi-platform index `@sha256:` digest on every `FROM`, `COPY --from=<image>`, and test fixture image (e.g. `POSTGRES_IMAGE` in `conftest.py`), rebuild via `build:image`, and scan with `trivy --config trivy.yaml image --skip-dirs '' --input <image.tar>` (or `<registry>/<slug>@<digest>`) per [containerize](../../../infra/references/containerize/GUIDE.md).

## GitHub Actions (`.github/workflows/*.yml`)

Resolve latest release tags to verified 40-hex commit SHAs (`owner/action@<sha> # vN.N.N`) and run `arbitre`. Note that [dependabot](../../../github/references/dependabot.md) refreshes pinned Actions monthly with a 7-day cooldown, while `arbitre update --min-age=0 --freeze --apply` handles on-demand bumps (see [ci-cd](../../../github/references/ci-cd/GUIDE.md)).

Raising the tested `mise` floor in `fmind/dot` requires checking release notes and updating all `mise` version pins together (`install.sh`, `mise.toml`, `README.md`, workflows, and skill templates). Run `rg` for the prior version, and rely on `tests/workstation/test_bootstrap.py` to enforce parity. Note that `self_update.auto` is `false` on the workstation and `mise run upgrade` skips mise itself, so use `mise self-update <version>` for an exact target.

## dprint (`dprint.jsonc`)

```sh
dprint config update --yes --recursive
```

Pass the project's cooldown flag (e.g. `--minimum-dependency-age P7D`) when configured, then run `dprint check` ([dprint](../dprint.md)).

## Agent skills

Update project-scoped vendor skills only per [vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md) (`DISABLE_TELEMETRY=1 npx --yes skills@<version> update -p -y` in a clean snapshot, followed by review).
