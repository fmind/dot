---
name: trivy
description: "Scan dependencies, IaC, images, and licenses, and generate SBOMs."
---

# Trivy

Scan non-`uv` dependencies, IaC, images, licenses, and SBOMs with committed [trivy.yaml](templates/trivy.yaml).

Set `exit-code: 1` to block, omit `secret` from `scan.scanners` so [betterleaks](../betterleaks.md) stays sole secret scanner (pure-Python repos without containers or IaC rely on `uv audit` and [arbitre](../../../github/references/arbitre.md)), and verify active scanners, severities, exclusions, and `ignore-unfixed` before claiming coverage (`uv.lock` and `aube-lock.yaml` carry no license metadata, so `license` evaluates container, OS, and installed package metadata).

## Workflow

### 1. Run scoped Trivy scans

- Always pass `--config trivy.yaml` explicitly, pass `--skip-dirs ''` on container images, and pass `--tf-vars` for OpenTofu modules.

```bash
trivy --config trivy.yaml fs .                                    # repo: deps, IaC, licenses (HIGH/CRITICAL, fixed)
trivy --config trivy.yaml config --severity MEDIUM,HIGH,CRITICAL . # IaC + Dockerfile misconfigs incl. MEDIUM
trivy --config trivy.yaml image --skip-dirs '' --scanners vuln,secret --input tmp/image.tar      # local tarball (check:image)
trivy --config trivy.yaml image --skip-dirs '' --scanners vuln,secret <registry>/<slug>@<digest> # pushed digest
trivy --config trivy.yaml image --skip-dirs '' --scanners '' --format cyclonedx -o sbom.json <registry>/<slug>@<digest>
trivy --config trivy.yaml fs --tf-vars terraform.example.tfvars . # OpenTofu modules
```

### 2. Wire weekly `security.yml` and periodic unfixed audits

- Pair Trivy with `uv audit --locked` inline in `.github/workflows/security.yml` ([github/ci-cd](../../../github/references/ci-cd/GUIDE.md)) rather than adding hidden `mise.toml` tasks.
- Because `trivy.yaml` sets `ignore-unfixed: true` and `severity: [HIGH, CRITICAL]` to avoid CI fatigue, run a periodic unfixed-CVE plus `MEDIUM` misconfig audit writing JSON with `umask 077` to an untracked `0600` path outside the repo, escalating unpatched `CRITICAL` runtime CVEs instead of ignoring them silently.

```yaml
# Inline step inside .github/workflows/security.yml:
- name: Scan IaC and non-uv locks with Trivy
  run: trivy --quiet --config trivy.yaml fs .
```

```bash
# periodic unfixed-CVE and MEDIUM misconfig audit:
trivy --config trivy.yaml fs --scanners vuln,misconfig --severity MEDIUM,HIGH,CRITICAL --ignore-unfixed=false --exit-code 0 --format json --output "$REPORT_PATH" .
```

### 3. Triage findings cleanly

- Ignore specific IDs, never severities: record accepted risks in `.trivyignore` with a `#` reason or path/expiry/license rules in `.trivyignore.yaml` (`--ignorefile`, see [filtering](https://trivy.dev/docs/latest/configuration/filtering/)).
- Route secret findings to [betterleaks](../betterleaks.md) for verification and authorized rotation.

## Gotchas

### Configuration and isolation

- **Isolate repo Trivy config**: Pass `--config trivy.yaml` explicitly (`--config` > `TRIVY_CONFIG` > `./trivy.yaml`), and set `TRIVY_CONFIG = "trivy.yaml"` (or `false`) and `TRIVY_NO_PROGRESS = "true"` in project `mise.toml` `[env]` so local runs match CI.
- **Avoid global `TRIVY_CONFIG`**: Prefer global `TRIVY_DISABLE_TELEMETRY=true` and `TRIVY_SKIP_VERSION_CHECK=true` so ad-hoc `trivy image` runs never inherit repo `skip-dirs`, and scan untrusted repos from outside with independent `--config`, `--ignorefile ''`, and `--skip-dirs ''`.
- **Disable telemetry in `trivy.yaml`**: Set `scan.disable-telemetry: true` and `scan.skip-version-check: true` (`--debug` verifies).

### Images and licenses

- **Pass `--skip-dirs ''` on images and untrusted skills**: Prevent repo `**/.venv` or `**/node_modules` exclusions from hiding `/app/.venv` packages or bundled files, and scan immutable `@<digest>` refs rather than mutable tags.
- **Surface skipped license tiers**: `severity: [HIGH, CRITICAL]` skips `MEDIUM` and `UNKNOWN` license hits (`LGPL`, `MPL`, `CC-BY-NC`, custom EULAs).
- **Run full license audits**: Pass `--scanners license --license-full --severity UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL` during release or dependency audits and resolve hits against distribution policy.

### Lockfiles, air-gap, and alternatives

- **Map `aube-lock.yaml`**: Add `pnpm:aube-lock\.yaml` in `scan.file-patterns`, since Trivy reads `uv.lock` natively.
- **Air-gapped runs**: Pre-cache DBs/checks and pass `--skip-db-update`, `--skip-java-db-update`, `--skip-check-update`, and `--offline-scan` ([air-gap docs](https://trivy.dev/docs/latest/advanced/air-gap/)), reporting DB age and gaps.
- **Vendor-diversified fallbacks**: Pin `osv-scanner` (`mise use --pin osv-scanner`) for multi-ecosystem lockfiles or `grype` plus `syft` (`mise use --pin grype syft`) for decoupled container and SBOM scans when avoiding Aqua tooling.

## Documentation

- [Trivy](https://trivy.dev)
- [Trivy releases](https://github.com/aquasecurity/trivy/releases)
- [Trivy changelog](https://github.com/aquasecurity/trivy/blob/main/CHANGELOG.md)
- Companion skills: [code-review](../code-review/GUIDE.md), [containerize](../../../infra/references/containerize/GUIDE.md), [github/ci-cd](../../../github/references/ci-cd/GUIDE.md).
