---
name: code-review
description: "Assess code and repository security, and verify findings and repairs."
---

# Code and Repository Security Review

Audit code and delivery controls across Go and Python repos while preserving intentional agent and admin autonomy.

## Workflow

### 1. Trace and verify controls

- Trace entry points, callers, config, errors, retries, and caches instead of trusting names, types, or prompts.
- Confirm derived-path writes stay strictly inside an allowlisted root (`os.Root`), and enforce [SSRF egress](../../engineering/references/web-security.md#ssrf-egress) at connect time.
- Prove claims as `confirmed`, `refuted`, or `unresolved` with a reproducer, add a failing-first test for shared fixes, and hunt variants.

### 2. Run layered scanners by stack

| Surface                     | Default checks                                                                                                                                                 |
| :-------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Secrets (all repos)**     | [betterleaks](betterleaks.md) (`fs` offline in `check`, full `git` history weekly in `security.yml`)                                                           |
| **Go code & deps**          | `golangci-lint` (`gosec`, `depguard`, `forbidigo`) + `mise run vuln` (`govulncheck`)                                                                           |
| **Python code & deps**      | `ruff` (`S*`) + `ty` + `uv audit --locked` + `UV_MALWARE_CHECK=1`                                                                                              |
| **Workflows & locks**       | [arbitre](../../github/references/arbitre.md) + [dependabot](../../github/references/dependabot.md)                                                            |
| **Containers & IaC**        | [trivy](trivy.md) (`config`, `fs`, `image`) + [containerize](../../infra/references/containerize.md) + [cloud-run](../../gcloud/references/cloud-run/GUIDE.md) |
| **AI & third-party skills** | [threat-model](threat-model.md), [ai-red-team](ai-red-team.md), [skill-security-review](skill-security-review.md)                                              |

## Gate & Report

- **Bound every claim**: Record revision, `path:line`, actor, input-to-operation trace, reproducer, scope, and minimal fix per [balancing](../../subagent/references/balancing.md).
- **Surface coverage gaps**: Treat missing tools, DBs, or locks as coverage gaps, and never count suppressions as fixes.

Method ideas adapted from [Trail of Bits skills](https://github.com/trailofbits/skills) under CC-BY-SA-4.0, no text copied.
