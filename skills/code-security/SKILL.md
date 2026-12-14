---
name: code-security
description: "Security, GDPR/EU AI Act/licenses, threat-model, vet skills, red-team: Betterleaks, Opengrep, Trivy, CodeQL, SonarQube."
---

# Code Security

Investigate and fix security defects with verified evidence, since scanners inform reasoning and never replace it.

This skill is named `code-security` to avoid colliding with Claude and Copilot `security-review`.

## Workflow

### Scope reviews and scanners

- Load the matching guide below for every active surface.
- Apply risk-gated fresh-session security review per [subagent](../subagent/SKILL.md) when crossing trust, IAM, or compliance boundaries.

### Encrypt files with `age`

- Pin `age` per project (`mise use --pin age`) and never print, log, or commit plaintext or private keys (`0600`).

```bash
# age file encryption (pin per project first):
age-keygen -o <key>
age -r <recipient> -o <file>.age <file>
# encrypt to multiple recipients via -R <recipients-file>, decrypt with:
age -d -i <key> <file>.age
```

## Task guides

<!-- guides:start -->

- [ai-red-team](references/ai-red-team/GUIDE.md): Red-team AI apps/agents (pytest probes, garak/promptfoo, PyRIT): injection, tool misuse, authority.
- [betterleaks](references/betterleaks.md): Scan the working tree and history for secrets, and handle confirmed exposure.
- [code-review](references/code-review/GUIDE.md): Assess code and repository security, and verify findings and repairs.
- [opengrep](references/opengrep.md): Run local intrafile and cross-file taint SAST scans with opengrep.
- [skill-security-review](references/skill-security-review/GUIDE.md): Review third-party skills and agent extensions for supply-chain risk.
- [sonarqube](references/sonarqube.md): SonarQube quality gates, issues, local scans, and server AI gates via sonar.
- [terms-review](references/terms-review.md): Review ToS, GDPR/EU AI Act, SPDX licenses, and DPAs for intended use.
- [threat-model](references/threat-model.md): Model attack paths, trust boundaries, abuse cases, and controls.
- [trivy](references/trivy/GUIDE.md): Scan dependencies, IaC, images, and licenses, and generate SBOMs.

<!-- guides:end -->

## Documentation

- [OWASP Cheat Sheets](https://cheatsheetseries.owasp.org/)
- [OWASP Agentic Top 10](https://genai.owasp.org/resource/owasp-top-10-for-agentic-applications-for-2026/)
- [MITRE ATLAS](https://atlas.mitre.org/)
- Companion skills: [full-review](../full-review/SKILL.md), [github](../github/SKILL.md), [infra](../infra/SKILL.md), [cloud-run](../gcloud/references/cloud-run/GUIDE.md).
