---
name: code-security
description: "Security, GDPR/EU AI Act/licenses, threat-model, vet skills, red-team: Betterleaks, Opengrep, Trivy, SonarQube."
---

# Code Security

Investigate and fix security defects with verified evidence, since scanners inform reasoning and never replace it.

This skill is named `code-security` to avoid colliding with Claude and Copilot `security-review`.

## Workflow

- Load the matching guide below for every active surface.
- Apply risk-gated fresh-session security review per [subagent](../subagent/SKILL.md) when crossing trust, IAM, or compliance boundaries.
- For standalone `age` file encryption and SOPS/KMS state encryption, use [state-encryption](../infra/references/state-encryption.md).

## Task guides

<!-- guides:start -->

- [ai-red-team](references/ai-red-team/GUIDE.md): Red-team AI apps/agents (Go/pytest probes, garak/promptfoo, PyRIT): injection, tool misuse, authority.
- [betterleaks](references/betterleaks.md): Scan the working tree and history for secrets, and handle confirmed exposure.
- [code-review](references/code-review.md): Assess code and repository security, and verify findings and repairs.
- [opengrep](references/opengrep.md): Run local intrafile and cross-file taint SAST scans with opengrep.
- [skill-security-review](references/skill-security-review.md): Review third-party skills and agent extensions for supply-chain risk.
- [sonarqube](references/sonarqube.md): SonarQube quality gates, issues, local scans, and server AI gates via sonar.
- [terms-review](references/terms-review.md): Review ToS, GDPR/EU AI Act, SPDX licenses, and DPAs for intended use.
- [threat-model](references/threat-model.md): Model attack paths, trust boundaries, abuse cases, and controls.
- [trivy](references/trivy/GUIDE.md): Scan dependencies, IaC, images, and licenses, and generate SBOMs.

<!-- guides:end -->

## Documentation

- [github](../github/SKILL.md)
- [infra](../infra/SKILL.md)
- [cloud-run](../gcloud/references/cloud-run/GUIDE.md)
- [state-encryption](../infra/references/state-encryption.md)
