---
name: code-security
description: "Security review, deep audits, GDPR/EU AI Act/licenses, threat-model, vet skills, AI red-team: Betterleaks, Trivy."
---

# Code Security

Investigate and fix security defects with verified evidence, since scanners inform reasoning and never replace it.

This skill is named `code-security` to avoid colliding with Claude and Copilot `security-review`.

## Workflow

- Load the matching guide below for every active surface.
- Apply risk-gated fresh-session security review per [subagent](../subagent/SKILL.md) when crossing trust, IAM, or compliance boundaries.

## Task guides

<!-- guides:start -->

- [ai-red-team](references/ai-red-team.md): Red-team AI apps and agents (Go/pytest probes, garak/promptfoo): injection, tool misuse, authority.
- [betterleaks](references/betterleaks.md): Scan the working tree and history for secrets, and handle confirmed exposure.
- [code-review](references/code-review.md): Assess code and repository security, model attack paths and trust boundaries, and verify findings and repairs.
- [deep-audit](references/deep-audit.md): Run multi-pass codebase security audits: state lifecycles, entry-point outliers, untrusted parsers, sharp edges, and agentic CI.
- [skill-security-review](references/skill-security-review.md): Review third-party skills and agent extensions for supply-chain risk.
- [terms-review](references/terms-review.md): Review ToS, GDPR/EU AI Act, SPDX licenses, and DPAs for intended use.
- [trivy](references/trivy.md): Scan dependencies, IaC, images, and licenses, and generate SBOMs.

<!-- guides:end -->

## Documentation

- [github](../github/SKILL.md)
- [infra](../infra/SKILL.md)
- [gcloud/cloud-run](../gcloud/references/cloud-run.md)
