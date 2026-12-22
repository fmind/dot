---
name: code-review
description: "Assess code and repository security, and verify findings and repairs."
---

# Code and Repository Security Review

Audit code and delivery controls across Python (`uv`) and Go repos while preserving intentional agent and admin autonomy.

## Workflow

### 1. Trace and verify controls

- Trace entry points, callers, config, errors, retries, and caches instead of trusting names, types, or prompts.
- Confirm derived-path writes stay strictly inside an allowlisted root with ownership proof, and enforce [ssrf-egress.md](references/ssrf-egress.md) at connect time.
- Prove claims as `confirmed`, `refuted`, or `unresolved` with a reproducer, add a failing-first test for shared fixes, and hunt variants.

### 2. Scan leaks and remove plaintext secrets

- Run working-tree and full-history scans per [betterleaks](../betterleaks.md), treating confirmed leaks as incidents.
- Inject runtime secrets via Secret Manager, `with-secret`, or encrypted stores instead of plaintext config.
- Avoid `/usr/bin/security -w` on third-party macOS Keychain items because ACL prompts block automation.

### 3. Audit locks and new packages

- Audit Python locks and PEP 723 scripts with `uv audit`, and audit Go dependencies with `govulncheck` via `mise run vuln` per [go/security-and-auth](../../../go/references/security-and-auth.md).
- Audit installed `npm:` and `pypi:` graphs in place via [installed mise tools](../../../mise/references/upgrade-tools/playbook.md#installed-mise-tools-npm-and-pypi).
- Vet new packages for hooks, loaders, and provenance, setting `UV_MALWARE_CHECK=1` (with preview flags per [Python foundation](../../../python/references/foundation/GUIDE.md#uv)) plus `no-build` or `exclude-newer`.

```bash
# Python lockfile (see Python foundation for preview flags if omitted from pyproject.toml):
uv audit --locked
# Python JSON output:
uv audit --output-format json --locked
# PEP 723 script:
uv audit --script <file> --locked
# Go module vulnerability scan:
mise run vuln
```

### 4. Scan IaC, deps, SAST, and licenses

- Use Ruff `S*` and `uv audit` for pure Python repos, and `gosec` plus `govulncheck` for Go repos.
- Add Trivy inline in `security.yml` per [trivy](../trivy/GUIDE.md) when containers, IaC, or other ecosystems exist.
- Layer [opengrep](../opengrep.md) taint rules or [sonarqube](../sonarqube.md) when project gates require them, and fix or justify `HIGH` and `CRITICAL` hits plus `MEDIUM` IaC and license hits.

### 5. Audit CI, containers, cloud, and AI boundaries

- Enforce `arbitre` in `check` per [arbitre](../../../github/references/arbitre.md) and locked CI Python runs via `UV_LOCKED: "1"` per [ci-cd](../../../github/references/ci-cd/GUIDE.md#principles).
- Enable [dependabot](../../../github/references/dependabot.md), opt into [codeql.yml](../../templates/codeql.yml) supporting Python and Go, and run weekly [OpenSSF Scorecard](https://securityscorecards.dev) on public or GHAS repos.
- Harden images per [containerize](../../../infra/references/containerize/GUIDE.md) and [cosign](../../../infra/references/cosign.md), cloud roles per [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md) and [opentofu](../../../infra/references/opentofu/GUIDE.md), and AI boundaries per [threat-model](../threat-model.md) and [ai-red-team](../ai-red-team/GUIDE.md).

```bash
# ad-hoc OpenSSF Scorecard audit:
scorecard --repo=github.com/<owner>/<repo> --format=json
```

## Gate & Report

### Automated gates

- **Local static gate**: `mise run check` runs offline checks across `betterleaks`, `arbitre`, Ruff, `ty`, `gosec`, and locks.
- **Scheduled and CD gates**: `security.yml` runs `betterleaks git`, `uv audit` or `govulncheck`, optional `trivy`, and `arbitre --online=strict`, while CD scans built images before promotion.

### Reporting discipline

- **Bound every claim**: Record revision, `path:line`, actor, input-to-operation trace, reproducer, scope, and minimal fix per [full-review](../../../full-review/SKILL.md).
- **Surface coverage gaps**: Treat missing tools, DBs, or locks as coverage gaps, and never count suppressions as fixes.

## Documentation

- [OpenSSF Scorecard](https://securityscorecards.dev)
- [Trail of Bits skills at `2be6433`](https://github.com/trailofbits/skills/tree/2be6433b39e009cd2b6fd3be1895f6b1faa5af9a): method ideas adapted under CC-BY-SA-4.0, no text copied.
- [skill-security-review](../skill-security-review/GUIDE.md)
