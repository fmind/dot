---
name: threat-model
description: "Model attack paths, trust boundaries, abuse cases, and controls."
---

# Threat Model

Surface plausible design-level abuse paths that change architecture, plans, or tests. [code-review](code-review/GUIDE.md) owns scanner runs and point vulnerabilities.

## Workflow

### 1. Require concrete end-to-end paths

- Trace assets, actors, flows, and trust boundaries directly in code, keeping only full chains (attacker capability -> entry point -> missing control -> impact).
- Turn critical unknowns into verification tasks, flag unverified owner claims, and route one-line bugs to [code-review](code-review/GUIDE.md).

### 2. Cover delivery and identity boundaries

- Audit authz and tenant isolation, CI/CD secret and OIDC boundaries, dependency and action substitution, and SLSA v1.x build provenance and digest attestation alongside runtime paths.
- On regulated GCP workloads, evaluate Zero-Trust perimeters explicitly: IAP or Cloud Armor on public entry points, Direct VPC Egress, Binary Authorization (`--binary-authorization=default`), and VPC Service Controls around BigQuery, GCS, and Agent Platform.

### 3. Stay read-only and preserve intentional autonomy

- Never probe live systems, run exploits, touch customer data, rotate keys, or alter controls without approval.
- Separate granted privileges from untrusted escalation without adding approval prompts to bypass-by-choice harnesses, handing AI, retrieval, and tool abuse paths (with paired legitimate controls) to [ai-red-team](ai-red-team/GUIDE.md).

### 4. Drive concrete design changes

- Report ranked paths, fail-closed controls with their verification tests, residual risks, and owner decisions.

## Documentation

- Upstream preview skill: `codex-security` (`threat-model` in `openai/plugins`), avoiding overlapping-trigger installs per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md)
- Adapted from [defending-code-reference-harness threat-model](https://github.com/anthropics/defending-code-reference-harness/blob/d3bea6b5793b5f3d59a75ebe69a58efa88383145/.claude/skills/threat-model/SKILL.md) (Apache-2.0), [Trail of Bits sharp-edges](https://github.com/trailofbits/skills/blob/7b9bd5f950f89a9ba71b249b9801c1a95be3928e/plugins/sharp-edges/skills/sharp-edges/SKILL.md), and [gstack CSO](https://github.com/garrytan/gstack/blob/960c3a8d6c4d14cb4c5e551a8847f8ec7c4267df/cso/SKILL.md)
- Companion skills: [skill-security-review](skill-security-review/GUIDE.md), [full-review](../../full-review/SKILL.md).
