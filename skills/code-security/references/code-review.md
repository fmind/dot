---
name: code-review
description: "Assess code and repository security, model attack paths and trust boundaries, and verify findings and repairs."
---

# Code Security Review & Threat Modeling

Audit code, delivery controls, and design-level attack paths across Go and Python repos while preserving intentional agent and admin autonomy.

## Design threat model

- **Trace full chains only**: Map assets, actors, flows, and trust boundaries (`capability -> entry point -> missing control -> impact`), turning critical unknowns into verification tasks and flagging unverified owner claims.
- **Delivery, identity & GCP perimeters**: Audit authz, tenant isolation, CI/CD secrets, OIDC, action substitution, SLSA v1.x provenance, digest attestation, and GCP Zero-Trust perimeters (IAP, Cloud Armor, Direct VPC Egress, private ingress per [production-hardening](../../gcloud/references/production-hardening.md)).
- **AI and agentic boundaries**: Map controls to **Google SAIF 2.0** (Agent Risk Map): least-privilege runtime SA, strict instruction-vs-data separation, HITL for destructive writes, RAG tenant ACL parity, artifact provenance, and anomaly logging.
- **Read-only boundary**: Never probe live systems, run exploits, touch customer data, rotate keys, or add prompts to bypass-by-choice harnesses.
- **Red-team handoff**: Hand AI and tool abuse paths with paired legitimate controls to [ai-red-team](ai-red-team.md), and route multi-pass repo audits, sharp-edge reviews, or agentic CI audits to [deep-audit](deep-audit.md).

## Code audit workflow

### 1. Trace and verify controls

- Trace entry points, callers, config, errors, retries, and caches instead of trusting names, types, or prompts.
- Confirm derived-path writes stay strictly inside an allowlisted root (`os.Root`), and enforce [SSRF egress](../../engineering/references/web-security.md#ssrf-egress) at connect time.
- Prove claims as `confirmed`, `refuted`, or `unresolved` with a reproducer, add a failing-first test for shared fixes, and hunt variants.

### 2. Run layered scanners by stack

| Surface                     | Default checks                                                                                                                                           |
| :-------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Secrets (all repos)**     | [betterleaks](betterleaks.md) (`fs` offline in `check`, full `git` history weekly in `security.yml`)                                                     |
| **Go code & deps**          | `golangci-lint` (`gosec`, `depguard`, `forbidigo`) + `mise run vuln` (`govulncheck`)                                                                     |
| **Python code & deps**      | `ruff` (`S*`) + `ty` + `uv audit --locked` + `UV_MALWARE_CHECK=1`                                                                                        |
| **Workflows & locks**       | [ci-cd](../../github/references/ci-cd.md) (`arbitre`) + [dependabot](../../github/references/dependabot.md)                                              |
| **Containers & IaC**        | [trivy](trivy.md) (`config`, `fs`, `image`) + [containerize](../../infra/references/containerize.md) + [cloud-run](../../gcloud/references/cloud-run.md) |
| **AI & third-party skills** | [ai-red-team](ai-red-team.md), [skill-security-review](skill-security-review.md)                                                                         |

## Gate & report

- **Bound every claim**: Record revision, `path:line`, actor, input-to-operation trace, reproducer, residual risk, and minimal fix per [balancing](../../subagent/references/balancing.md).
- **Surface coverage gaps**: Treat missing tools, DBs, or locks as coverage gaps, and never count suppressions as fixes.

Method ideas adapted from [Trail of Bits skills](https://github.com/trailofbits/skills) under CC-BY-SA-4.0, no text copied.
