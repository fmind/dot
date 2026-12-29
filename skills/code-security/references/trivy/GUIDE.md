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

- Pass `--config trivy.yaml` explicitly, `--skip-dirs ''` on images, and `--tf-vars` for OpenTofu modules.
- Wire Trivy in `[tasks.secure]` (called weekly in `security.yml` per [github/ci-cd](../../../github/references/ci-cd/GUIDE.md)), running periodic audits under `umask 077` to a `0600` path outside the repo.
- Ignore specific IDs with reasons in `.trivyignore` or `.trivyignore.yaml`, never severities ([filtering docs](https://trivy.dev/docs/latest/configuration/filtering/)).
- Set `ignorefile: .trivyignore.yaml` in `trivy.yaml` (or pass `--ignorefile`) because Trivy auto-loads `.trivyignore` only.
- Pass `--ignorefile /dev/null` on unfiltered deployed-image scans so repo waivers never mask runtime evidence.

```yaml
# .trivyignore.yaml
misconfigurations:
  - id: DS-0026
    paths: [Dockerfile]
    statement: Cloud Run probes /health via startup_probe and liveness_probe.
vulnerabilities:
  - id: CVE-2026-000001
    expired_at: 2027-03-01
    paths: [.mise/locks/npm-tool/1.0.0/aube-lock.yaml]
    statement: Dev-only dependency, not shipped in the production image.
```

```bash
# repo: deps, IaC, licenses (HIGH/CRITICAL, fixed):
trivy --config trivy.yaml fs .
# IaC + Dockerfile misconfigs incl. MEDIUM:
trivy --config trivy.yaml config --severity MEDIUM,HIGH,CRITICAL .
# local tarball and pushed digest (keep --skip-dirs '' for /app/.venv and --ignorefile /dev/null against repo waivers):
trivy --config trivy.yaml image --skip-dirs '' --ignorefile /dev/null --scanners vuln,secret --input tmp/image.tar
trivy --config trivy.yaml image --skip-dirs '' --ignorefile /dev/null --scanners vuln,secret <registry>/<slug>@<digest>
# CycloneDX SBOM from digest:
trivy --config trivy.yaml image --skip-dirs '' --scanners '' --format cyclonedx -o sbom.json <registry>/<slug>@<digest>
# OpenTofu modules and periodic unfixed/MEDIUM audit:
trivy --config trivy.yaml fs --tf-vars terraform.example.tfvars .
trivy --config trivy.yaml fs --scanners vuln,misconfig --severity MEDIUM,HIGH,CRITICAL --ignore-unfixed=false --exit-code 0 --format json --output "$REPORT_PATH" .
```

## Gotchas

- **Explicit `--config` only**: Set `TRIVY_NO_PROGRESS = "true"` in `mise.toml` `[env]`, and never set global `TRIVY_CONFIG`, so `trivy image` ignores repo `skip-dirs`.
- **Disable telemetry**: Set `TRIVY_DISABLE_TELEMETRY=true` and `TRIVY_SKIP_VERSION_CHECK=true` globally.
- **Untrusted repos**: Scan from outside with independent `--config`, `--ignorefile /dev/null`, and `--skip-dirs ''`.
- **Digests without exclusions**: Pass `--skip-dirs ''` so repo excludes cannot hide `/app/.venv`, and scan `@<digest>` instead of mutable tags.
- **Full license audit**: Pass `--scanners license --license-full --severity UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL` on releases.
- Default `HIGH,CRITICAL` skips `LGPL`, `MPL`, `CC-BY-NC`, and custom EULAs.
- **Map non-standard lockfiles**: `templates/trivy.yaml` maps `pnpm:aube-lock\.yaml` and `gomod:tools/.*\.mod$` in `scan.file-patterns`, while `uv.lock` parses natively.
- **Air-gapped runs**: Pre-cache DBs and pass `--skip-db-update`, `--skip-java-db-update`, `--skip-check-update`, and `--offline-scan` ([air-gap docs](https://trivy.dev/docs/latest/advanced/air-gap/)).
- **Pin Trivy actions by SHA**: Never use mutable `aquasecurity/trivy-action` or `setup-trivy` tags.
- Require SHA pins via `arbitre`, cosign-verified binaries, and a `2d` cooldown.
- **Fallbacks**: Pin `osv-scanner` for multi-ecosystem locks, or `grype` plus `syft` for containers and SBOMs, via `mise use --pin`.
