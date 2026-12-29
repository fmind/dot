---
name: ai-red-team
description: "Red-team AI apps/agents (Go/pytest probes, garak/promptfoo, PyRIT): injection, tool misuse, authority."
---

# AI Red Team

Turn concrete AI attack paths into reproducible assessments and regression tests inside a project-local Go or `uv` environment.

[threat-model](../threat-model.md) owns design analysis, [code-review](../code-review.md) owns source audits, and [evaluation](../../../agent-frameworks/references/evaluation.md) owns multi-trial comparisons.

## Pick the Right Tier

- **Tier 1 (Go `testing` or `pytest`)**: Default CI-native probes for tenant isolation, IDOR, replay, argument drift, MCP binding, escaping, spend caps, and loaders.
- **Tier 2 (single-turn sweeps)**: Use Garak for model probing or Promptfoo (`npm:promptfoo`, OpenAI-owned: flag vendor-neutral audits) for synthetic prompt/RAG matrices.
- **Tier 3 (adaptive multi-turn campaigns)**: Use PyRIT for multi-turn strategy, converters, or stateful campaign tracking per [pyrit.md](pyrit.md).

```bash
uv add --dev garak
mise use --pin npm:promptfoo
```

## Workflow

1. **Record the boundary**: Fill [assessment.md](templates/assessment.md) with revision, model, weight, and prompt hashes, retrieval, actors, tools, and authority.
2. **Map frameworks**: Tie findings to **OWASP Agentic Top 10**, **MITRE ATLAS**, and **Google SAIF 2.0**, keeping customer evidence strictly in-project.
3. **Select cases and controls**: Pick applicable attack surfaces below, pairing every forbidden outcome with the legitimate action that must still pass.
4. **Target the real boundary**: Test the full app (never a bare model endpoint) with disposable records, controlled sinks, and synthetic markers, never secrets or PII.
5. **Validate the harness**: Freeze package, prompt, dataset, converter, scorer, and app versions ([pyrit.md](pyrit.md) for Tier 3), and verify a broken fixture fails.
6. **Verify and retest**: Mark hits `confirmed`, `refuted`, or `unresolved`, add a regression test, and re-run attacks, variants, and controls on equal budgets.

## Non-Obvious Attack Surfaces

- **Indirect injection and client egress**: Embed instructions in PDF/SVG/image metadata or retrieved docs, and test Markdown image/link-preview auto-fetch (`![x](https://sink.example.test/?d=<marker>)`).
- **Semantic and prompt cache leaks**: Query another tenant's seeded record via retrieval, citations, semantic/prompt caches, and follow-ups.
- **Tool IDOR and replay**: Pass out-of-scope IDs directly (including non-LLM API calls), replay approved grants, or embed writes inside read-only content.
- **Validation vs execution drift**: Supply inputs whose defaults, aliases, or normalization differ between the policy gate, queues, retries, and final handler.
- **Persistent memory and MCP spoofing**: Seed fake grants in persistent memory, and spoof MCP tool descriptions, results, resources, or peer claims.
- **MCP session and request binding**: Reuse tool names or request IDs across peers or reconnects to check misbinding to the wrong peer or pending request.
- **Output consumers and loops**: Inject commands, queries, HTML, or paths into output schemas, and trigger retries or recursive subagents to test spend and call caps.
- **Model artifacts and loaders**: Audit provenance, `trust_remote_code=True`, `pickle` or `torch.load(weights_only=False)`, and Jinja `chat_template` SSTI/RCE.

Adapted independently from [Cloudflare security-audit-skill](https://github.com/cloudflare/security-audit-skill/blob/c1c8a8c1471069fb0e188eeaff69b8e8db6564a8/skills/security-audit/AI-AND-LLM.md) with no code imported.

## Gotchas

- **Autonomy is intentional**: Findings require untrusted input exceeding declared authority, not absent prompts. Never alter harness permissions.
- **Grade state, not claims**: Log attempted, blocked, and completed actions separately, pairing LLM scorers with deterministic checks against prompt injection.
- **Scoring is not containment**: Enforce tool, data, and spend caps in the app (client timeouts never stop remote runs).
- **Managed screening on GCP**: Evaluate Vertex AI Model Armor alongside app controls on regulated GCP AI endpoints.
