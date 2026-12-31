---
name: trivy
description: "Scan dependencies, IaC, images, and licenses, and generate SBOMs."
---

# Trivy

Scan non-`uv` dependencies, IaC, images, licenses, and SBOMs with committed [trivy.yaml](../templates/trivy.yaml).

- **Secret split**: `trivy.yaml` omits `secret` for repo `fs` scans owned by [betterleaks](betterleaks.md), while `trivy image` passes `--scanners vuln,secret`.
- **When to skip**: Pure Python uses `uv audit` and [arbitre](../../github/references/ci-cd.md#arbitre-workflow-linting), and Go adds `govulncheck` ([go/foundation](../../go/references/foundation.md)).
- **License gap**: `uv.lock` and `aube-lock.yaml` carry no license data, so `license` covers container, OS, and installed packages.

## Workflow

1. **Pin config and flags**: Pass `--config trivy.yaml` explicitly, `--skip-dirs ''` on images, and `--tf-vars` for OpenTofu modules.
1. **Wire scheduled scans**: Run Trivy in `[tasks.secure]` (called weekly in `security.yml` per [github/ci-cd](../../github/references/ci-cd.md)), writing periodic audits under `umask 077` to a `0600` path outside the repo.
1. **Scope waivers explicitly**: Ignore specific IDs with reasons in `.trivyignore` or `.trivyignore.yaml` (never severities per [filtering docs](https://trivy.dev/docs/latest/configuration/filtering/)), setting `ignorefile: .trivyignore.yaml` in `trivy.yaml` because Trivy auto-loads `.trivyignore` only.
1. **Verify deployed images unfiltered**: Pass `--ignorefile /dev/null` on deployed-image scans so repo waivers never mask runtime evidence.

```yaml
# .trivyignore.yaml
misconfigurations:
  - id: <CHECK-ID>
    paths: [Dockerfile]
    statement: Cloud Run probes /health via startup_probe and liveness_probe.
vulnerabilities:
  - id: <CVE-ID>
    expired_at: <YYYY-MM-DD>
    paths: [<lockfile-path>]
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
- **Full license audit**: Pass `--scanners license --license-full --severity UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL` on releases because default `HIGH,CRITICAL` skips `LGPL`, `MPL`, `CC-BY-NC`, and custom EULAs.
- **Map non-standard lockfiles**: Use `scan.file-patterns` in [trivy.yaml](../templates/trivy.yaml) for non-standard lockfile names.
- **Air-gapped runs**: Pre-cache DBs and pass `--skip-db-update`, `--skip-java-db-update`, `--skip-check-update`, and `--offline-scan` ([air-gap docs](https://trivy.dev/docs/latest/advanced/air-gap/)).
- **Pin Trivy actions by SHA**: Never use mutable `aquasecurity/trivy-action` or `setup-trivy` tags, enforcing SHA pins via [arbitre](../../github/references/ci-cd.md#arbitre-workflow-linting), cosign-verified binaries, and the release cooldown in [mise](../../mise/SKILL.md).
- **Fallbacks**: Add `osv-scanner` for multi-ecosystem locks, or `grype` plus `syft` for containers and SBOMs, to project `mise.toml` and run `mise lock && mise install`.
