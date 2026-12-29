---
name: threat-model
description: "Model attack paths, trust boundaries, abuse cases, and controls."
---

# Threat Model

Surface design-level abuse paths that change architecture, plans, or tests. [code-review](code-review.md) owns scanner runs and point bugs.

## Workflow

- **Trace full chains only**: Map assets, actors, flows, and trust boundaries in code (`capability -> entry point -> missing control -> impact`).
- Turn critical unknowns into verification tasks and flag unverified owner claims.
- **Delivery and identity boundaries**: Audit authz, tenant isolation, CI/CD secrets, OIDC, action substitution, SLSA v1.x provenance, and digest attestation.
- **GCP Zero-Trust perimeters**: Verify IAP or Cloud Armor, Direct VPC Egress, Binary Authorization, and VPC Service Controls per [networking-edge](../../gcloud/references/networking-edge/GUIDE.md).
- **AI and agentic boundaries**: Map controls to **Google SAIF 2.0** (Agent Risk Map): least-privilege runtime SA and strict instruction-vs-data separation.
- Include HITL for destructive writes, RAG tenant ACL parity, artifact provenance, and anomaly logging.
- **Stay read-only and preserve autonomy**: Never probe live systems, run exploits, touch customer data, rotate keys, or add prompts to bypass-by-choice harnesses.
- **Hand off and report**: Send AI/tool abuse paths with paired legitimate controls to [ai-red-team](ai-red-team/GUIDE.md).
- Report ranked paths, fail-closed controls with verification tests, residual risks, and owner decisions.
