---
name: trivy
description: "Scan dependencies, IaC, images, and licenses, and generate SBOMs."
---

# Trivy

Scan non-`uv` dependencies, IaC, images, licenses, and SBOMs with committed [trivy.yaml](templates/trivy.yaml).

- **Secret scanner split**: `trivy.yaml` omits `secret` for repo `fs` scans owned by [betterleaks](../betterleaks.md), while `trivy image` passes `--scanners vuln,secret` for image layers.
- **When to skip Trivy**: Pure Python repos use `uv audit` and [arbitre](../../../github/references/arbitre.md), and Go repos add `govulncheck` per [go/security-and-auth](../../../go/references/security-and-auth.md).
- **License metadata gap**: `uv.lock` and `aube-lock.yaml` carry no license data, so `license` checks container, OS, and installed packages.

## Workflow

### 1. Run scoped Trivy scans

- Always pass `--config trivy.yaml` explicitly, `--skip-dirs ''` on container images, and `--tf-vars` for OpenTofu modules.

```bash
# repo: deps, IaC, licenses (HIGH/CRITICAL, fixed):
trivy --config trivy.yaml fs .
# IaC + Dockerfile misconfigs incl. MEDIUM (periodic/review audit; check inherits trivy.yaml HIGH,CRITICAL):
trivy --config trivy.yaml config --severity MEDIUM,HIGH,CRITICAL .
# local tarball (check:image) and pushed digest:
trivy --config trivy.yaml image --skip-dirs '' --scanners vuln,secret --input tmp/image.tar
trivy --config trivy.yaml image --skip-dirs '' --scanners vuln,secret <registry>/<slug>@<digest>
# CycloneDX SBOM from digest:
trivy --config trivy.yaml image --skip-dirs '' --scanners '' --format cyclonedx -o sbom.json <registry>/<slug>@<digest>
# OpenTofu modules:
trivy --config trivy.yaml fs --tf-vars terraform.example.tfvars .
```

### 2. Wire weekly `security.yml` and unfixed audits

- Pair Trivy inline in `.github/workflows/security.yml` per [github/ci-cd](../../../github/references/ci-cd/GUIDE.md) instead of hiding it in `mise.toml`.
- Run a periodic unfixed-CVE and `MEDIUM` misconfig audit with `umask 077` to an untracked `0600` path outside the repo, escalating unpatched `CRITICAL` runtime CVEs.

```yaml
- name: Scan IaC and non-uv locks with Trivy
  run: trivy --quiet --config trivy.yaml fs .
```

```bash
# periodic unfixed-CVE and MEDIUM misconfig audit:
trivy --config trivy.yaml fs --scanners vuln,misconfig --severity MEDIUM,HIGH,CRITICAL --ignore-unfixed=false --exit-code 0 --format json --output "$REPORT_PATH" .
```

### 3. Triage findings cleanly

- Ignore specific IDs with reasons in `.trivyignore` or `.trivyignore.yaml` (`--ignorefile`) per [filtering docs](https://trivy.dev/docs/latest/configuration/filtering/), never severities.
- Route secret findings to [betterleaks](../betterleaks.md) for verification and authorized rotation.

## Gotchas

### Configuration and isolation

- **Pin config explicitly**: Set `TRIVY_NO_PROGRESS = "true"` in project `mise.toml` `[env]` and pass `--config trivy.yaml` explicitly on every scan (never set `TRIVY_CONFIG` globally or in project `[env]`, so ad-hoc `trivy image` ignores repo `skip-dirs`).
- **Keep telemetry disabled**: Set `TRIVY_DISABLE_TELEMETRY=true` and `TRIVY_SKIP_VERSION_CHECK=true` globally alongside `trivy.yaml`.
- **Untrusted repos**: Scan from outside with independent `--config`, `--ignorefile ''`, and `--skip-dirs ''`.

### Images and licenses

- **Scan digests without exclusions**: Pass `--skip-dirs ''` so repo excludes cannot hide `/app/.venv` packages, and scan `@<digest>` instead of mutable tags.
- **Run full license audits**: Default `HIGH,CRITICAL` skips `MEDIUM` and `UNKNOWN` licenses (`LGPL`, `MPL`, `CC-BY-NC`, custom EULAs), so pass `--scanners license --license-full --severity UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL` on release audits.

### Lockfiles, air-gap, and alternatives

- **Map `aube-lock.yaml`**: `templates/trivy.yaml` adds `pnpm:aube-lock\.yaml` in `scan.file-patterns`, while `uv.lock` is read natively.
- **Air-gapped runs**: Pre-cache DBs and pass `--skip-db-update`, `--skip-java-db-update`, `--skip-check-update`, and `--offline-scan` per [air-gap docs](https://trivy.dev/docs/latest/advanced/air-gap/).
- **Supply-chain audit (`CVE-2026-33634`)**: Flag mutable `aquasecurity/trivy-action` or `aquasecurity/setup-trivy` tags compromised in early 2026 (`v0.69.4`), requiring SHA pins via `arbitre`, cosign-verified binaries, and a `2d` cooldown.
- **Vendor-diversified fallbacks**: Pin `osv-scanner` for multi-ecosystem locks or `grype` plus `syft` for containers and SBOMs via `mise use --pin`.

## Documentation

- [Trivy](https://trivy.dev)
- [Trivy releases](https://github.com/aquasecurity/trivy/releases)
- [Trivy changelog](https://github.com/aquasecurity/trivy/blob/main/CHANGELOG.md)
- [code-review](../code-review/GUIDE.md)
- [containerize](../../../infra/references/containerize/GUIDE.md)
- [github/ci-cd](../../../github/references/ci-cd/GUIDE.md)
