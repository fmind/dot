---
name: trivy
description: "Scan dependencies, IaC, images, and licenses, and generate SBOMs."
---

# Trivy

Scan non-`uv` dependencies, IaC, images, licenses, and SBOMs with committed [trivy.yaml](templates/trivy.yaml).

- **Secret split**: `trivy.yaml` omits `secret` for repo `fs` scans owned by [betterleaks](../betterleaks.md), while `trivy image` passes `--scanners vuln,secret`.
- **When to skip**: Pure Python uses `uv audit` and [arbitre](../../../github/references/arbitre.md), and Go adds `govulncheck` ([go/security-and-auth](../../../go/references/security-and-auth.md)).
- **License gap**: `uv.lock` and `aube-lock.yaml` carry no license data, so `license` covers container, OS, and installed packages.

## Workflow

### 1. Run scoped scans

- Pass `--config trivy.yaml` explicitly, `--skip-dirs ''` on images, and `--tf-vars` for OpenTofu modules.

```bash
# repo: deps, IaC, licenses (HIGH/CRITICAL, fixed):
trivy --config trivy.yaml fs .
# IaC + Dockerfile misconfigs incl. MEDIUM:
trivy --config trivy.yaml config --severity MEDIUM,HIGH,CRITICAL .
# local tarball (check:image) and pushed digest:
trivy --config trivy.yaml image --skip-dirs '' --scanners vuln,secret --input tmp/image.tar
trivy --config trivy.yaml image --skip-dirs '' --scanners vuln,secret <registry>/<slug>@<digest>
# CycloneDX SBOM from digest:
trivy --config trivy.yaml image --skip-dirs '' --scanners '' --format cyclonedx -o sbom.json <registry>/<slug>@<digest>
# OpenTofu modules:
trivy --config trivy.yaml fs --tf-vars terraform.example.tfvars .
```

### 2. Wire `security.yml` and periodic audits

- Run Trivy inline in `.github/workflows/security.yml` ([github/ci-cd](../../../github/references/ci-cd/GUIDE.md)), not hidden in `mise.toml`.
- Run periodic unfixed-CVE and `MEDIUM` misconfig audits under `umask 077` to a `0600` path outside the repo.

```yaml
- name: Scan IaC and non-uv locks with Trivy
  run: trivy --quiet --config trivy.yaml fs .
```

```bash
# periodic unfixed-CVE and MEDIUM misconfig audit:
trivy --config trivy.yaml fs --scanners vuln,misconfig --severity MEDIUM,HIGH,CRITICAL --ignore-unfixed=false --exit-code 0 --format json --output "$REPORT_PATH" .
```

### 3. Triage findings

- Ignore specific IDs with reasons in `.trivyignore` or `.trivyignore.yaml` (`--ignorefile`), never severities ([filtering docs](https://trivy.dev/docs/latest/configuration/filtering/)).
- Route secret findings to [betterleaks](../betterleaks.md) for verification and authorized rotation.

## Gotchas

### Config and isolation

- **Explicit `--config` only**: Set `TRIVY_NO_PROGRESS = "true"` in `mise.toml` `[env]`, and never set `TRIVY_CONFIG`, so ad-hoc `trivy image` ignores repo `skip-dirs`.
- **Disable telemetry**: Set `TRIVY_DISABLE_TELEMETRY=true` and `TRIVY_SKIP_VERSION_CHECK=true` globally.
- **Untrusted repos**: Scan from outside with independent `--config`, `--ignorefile ''`, and `--skip-dirs ''`.

### Images and licenses

- **Digests without exclusions**: Pass `--skip-dirs ''` so repo excludes cannot hide `/app/.venv`, and scan `@<digest>` instead of mutable tags.
- **Full license audit**: Pass `--scanners license --license-full --severity UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL` on releases because default `HIGH,CRITICAL` skips `LGPL`, `MPL`, `CC-BY-NC`, and custom EULAs.

### Locks, air-gap, and CI supply chain

- **Map `aube-lock.yaml`**: `templates/trivy.yaml` maps `pnpm:aube-lock\.yaml` in `scan.file-patterns`, while `uv.lock` parses natively.
- **Air-gapped runs**: Pre-cache DBs and pass `--skip-db-update`, `--skip-java-db-update`, `--skip-check-update`, and `--offline-scan` ([air-gap docs](https://trivy.dev/docs/latest/advanced/air-gap/)).
- **Pin Trivy actions by SHA**: Never use mutable `aquasecurity/trivy-action` or `setup-trivy` tags. Require SHA pins via `arbitre`, cosign-verified binaries, and a `2d` cooldown.
- **Fallbacks**: Pin `osv-scanner` for multi-ecosystem locks, or `grype` plus `syft` for containers and SBOMs, via `mise use --pin`.

## Documentation

- [Trivy](https://trivy.dev)
- [Trivy releases](https://github.com/aquasecurity/trivy/releases)
- [code-review](../code-review/GUIDE.md)
- [containerize](../../../infra/references/containerize/GUIDE.md)
