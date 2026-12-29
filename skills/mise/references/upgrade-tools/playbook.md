# Upgrade Playbook

Per-ecosystem commands for [upgrade-tools](GUIDE.md): bump, re-lock, pass `mise run check` and `mise run test`, then advance.

## mise (`mise.toml`, `mise.lock`)

- In `fmind/dot`, run `mise run upgrade`.
- In pinned repos under `[tool_config] locked = true`, run `dot tool mise upgrade` (`--exclude <tool>`, `--dry-run`, `--json`) to lock bumped specs first and roll back on failure.
- Roll back failed installs with `git checkout -- mise.toml mise.lock`, and align `.python-version` and CI pins with `mise.toml`.
- Managed workstations use `self_update.auto = true` (weekly, 48h cooldown), raising `min_version` only for required features or CVEs (`install.sh`, `mise.toml`, workflows, and templates together in `fmind/dot`).

```bash
dot tool mise upgrade
# preview or hold a tool back:
dot tool mise upgrade --dry-run --json
dot tool mise upgrade --exclude <tool>
# standalone fallback without dot (or urgent CVE with --minimum-release-age 0d):
mise audit --no-global --json
mise lock --yes <tool>@<version> && mise install
mise prune --dry-run
```

## Python, Go, OpenTofu & Images

```bash
# Python (probe next CPython minor before bumping .python-version):
uv lock --upgrade --dry-run && uv lock --upgrade
UV_MALWARE_CHECK=1 uv sync --all-groups --locked  # see python/foundation#uv for preview flags
# Go (bump go directive and mise.toml together):
go get -u ./... && go get -u tool && go mod tidy && go fix -diff ./...
# OpenTofu (add tofu providers lock for mirrors only):
tofu init -upgrade
# Containers (refresh tag + @sha256: digest on every FROM/COPY --from):
trivy --config trivy.yaml image --scanners vuln,secret --skip-dirs '' --input <image.tar>
```

## GitHub Actions, dprint & Agent Skills

- Resolve release tags to 40-hex SHAs (`owner/action@<sha> # vN.N.N`) and run `arbitre` per [ci-cd](../../../github/references/ci-cd/GUIDE.md).
- Pass the project cooldown flag (`--minimum-dependency-age P2D`) to `dprint config update`, and re-vet vendor skills before updating per [vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md).

```bash
arbitre update --apply  # uses arbitre.yaml 7d cooldown, --min-age=0 only for urgent CVEs
dprint config update --minimum-dependency-age P2D --yes --recursive
DISABLE_TELEMETRY=1 npx --yes skills@<version> update -p -y
```

## Installed mise tools (npm and pypi)

- Filter `mise ls --json --installed` to `active` entries and report gaps for missing locks or skipped packages (send only names and versions externally).

```bash
trivy --config <reviewed-policy.yaml> fs --skip-dirs '' --ignorefile '' --scanners vuln --severity UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL --ignore-unfixed=false --file-patterns 'pnpm:aube-lock\.yaml' <install-dir>
uvx --no-build --from 'pip-audit==<version>' pip-audit --path <install>/.mise-uv/.venv/lib/python3.*/site-packages
```
