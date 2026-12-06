---
name: trivy
description: "Scan dependencies, IaC, images, and licenses, and generate SBOMs."
---

# Trivy

Scan non-`uv` dependencies, IaC, images, licenses, and SBOMs with committed [trivy.yaml](templates/trivy.yaml). Set `exit-code: 1` to block, and omit `secret` from `scan.scanners` so [betterleaks](../betterleaks.md) stays sole secret scanner (pure-Python repos without containers or IaC rely on `uv audit` + [jactionlint](../../../github/references/jactionlint.md)). Check active scanners, severities, exclusions, and `ignore-unfixed` before claiming coverage (`uv.lock` and `aube-lock.yaml` carry no license metadata, so `license` evaluates container/OS and installed package metadata).

## Commands

```bash
trivy --config trivy.yaml fs .                                    # repository: deps, IaC, licenses (HIGH/CRITICAL, fixed)
trivy --config trivy.yaml config --severity MEDIUM,HIGH,CRITICAL . # IaC + Dockerfile misconfigs including MEDIUM (e.g. GCS uniform access)
trivy --config trivy.yaml image --skip-dirs '' --scanners vuln,secret --input tmp/image.tar      # local image tarball, before any push (check:image)
trivy --config trivy.yaml image --skip-dirs '' --scanners vuln,secret <registry>/<slug>@<digest> # pushed image, by immutable digest (audit licenses via SBOM)
trivy --config trivy.yaml image --skip-dirs '' --format cyclonedx -o sbom.json <registry>/<slug>@<digest>
trivy --config trivy.yaml fs --tf-vars terraform.example.tfvars . # OpenTofu modules need variables to evaluate
```

## Mise Task

Wire `check:scan` into `check:network` (or `check`) per [mise](../../../mise/SKILL.md) and [task conventions](../../../mise/references/task-conventions.md#conventions), alongside `check:vuln` (`uv audit` for `uv.lock` semantics). Because `trivy.yaml` sets `ignore-unfixed: true` and `severity: [HIGH, CRITICAL]` to avoid CI alert fatigue, run a periodic unfixed-CVE + `MEDIUM` misconfig audit writing JSON with `umask 077` to an untracked `0600` path outside the repo (`trivy --config trivy.yaml fs --scanners vuln,misconfig --severity MEDIUM,HIGH,CRITICAL --ignore-unfixed=false --exit-code 0 --format json --output "$REPORT_PATH" .`), and escalate unpatched `CRITICAL` runtime CVEs instead of ignoring them silently:

```toml
[tasks."check:scan"]
description = "Scan dependencies, IaC, and licenses (Trivy)"
run = "trivy --config trivy.yaml fs ."
```

## Triage

1. **Ignore IDs, never severities**: document accepted risks in `.trivyignore` (with `#` reason) or path/expiry/license rules in `.trivyignore.yaml` (`--ignorefile`, see [filtering](https://trivy.dev/docs/latest/configuration/filtering/)).
1. **Route secrets to [betterleaks](../betterleaks.md)** for verification and authorized rotation.

## Gotchas

- **Isolate repo Trivy config and logs**: pass `--config trivy.yaml` explicitly (`--config` > `TRIVY_CONFIG` > `./trivy.yaml`), and set `TRIVY_CONFIG = "trivy.yaml"` (or `false`) and `TRIVY_NO_PROGRESS = "true"` in project `mise.toml` `[env]` so local runs match CI. Avoid setting global `TRIVY_CONFIG` in workstation env (prefer global `TRIVY_DISABLE_TELEMETRY=true` and `TRIVY_SKIP_VERSION_CHECK=true` so ad-hoc `trivy image` runs never silently inherit repo `skip-dirs`). Scan untrusted repos from outside with independent `--config`, `--ignorefile ''`, and `--skip-dirs ''`.
- **Disable telemetry in `trivy.yaml`**: set `scan.disable-telemetry: true` and `scan.skip-version-check: true` (`--debug` verifies).
- **Pass `--skip-dirs ''` on images and untrusted skills** so repo `**/.venv` or `**/node_modules` exclusions do not hide `/app/.venv` packages or bundled files, and scan immutable `@<digest>` refs rather than mutable tags.
- **Keep license gates honest**: `severity: [HIGH, CRITICAL]` skips `MEDIUM`/`UNKNOWN` license hits (such as `LGPL`, `MPL`, `CC-BY-NC`, or custom EULAs). Pass `--scanners license --license-full --severity UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL` during release or dependency audits and resolve hits against project distribution policy instead of blanket ignores.
- **Map `aube-lock.yaml`**: Trivy reads `uv.lock` natively but needs `pnpm:aube-lock\.yaml` in `scan.file-patterns`.
- **Air-gapped runs**: pre-cache DBs/checks and pass `--skip-db-update`, `--skip-java-db-update`, `--skip-check-update`, and `--offline-scan` ([air-gap docs](https://trivy.dev/docs/latest/advanced/air-gap/)), reporting DB age and gaps.

## Documentation

- [Trivy](https://trivy.dev) · [releases](https://github.com/aquasecurity/trivy/releases) · [changelog](https://github.com/aquasecurity/trivy/blob/main/CHANGELOG.md)
- Companion skills: [code-review](../code-review/GUIDE.md), [containerize](../../../infra/references/containerize/GUIDE.md), [github/ci-cd](../../../github/references/ci-cd/GUIDE.md).
