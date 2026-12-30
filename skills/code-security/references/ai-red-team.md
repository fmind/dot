---
name: ai-red-team
description: "Red-team AI apps and agents (Go/pytest probes, garak/promptfoo): injection, tool misuse, authority."
---

# AI Red Team

Turn concrete AI attack paths into reproducible assessments and regression tests inside a project-local Go or `uv` environment.

[threat-model](threat-model.md) owns design analysis, [code-review](code-review.md) owns source audits, and [evaluation](../../agent-frameworks/references/evaluation.md) owns multi-trial comparisons.

## Pick the Right Tier

- **Tier 1 (Go `testing` or `pytest`, default)**: CI-native probes for tenant isolation, IDOR, replay, argument drift, MCP binding, escaping, spend caps, and loaders.
- **Tier 2 (single-turn sweeps, opt-in)**: Use `garak` for model probing or `npm:promptfoo` for synthetic prompt/RAG matrices when broader sweeps are requested.

## Workflow

1. **Record the boundary**: Capture revision, model, prompt hash, retrieval snapshot, actors, tools, and declared authority before testing.
2. **Map frameworks**: Tie findings to **OWASP Agentic Top 10**, **MITRE ATLAS**, and **Google SAIF 2.0**, keeping customer evidence strictly in-project.
3. **Target the real boundary**: Test the full app (never a bare model endpoint) with disposable records, controlled sinks, and synthetic markers.
   - Pair every forbidden outcome with a legitimate control that must still pass.
4. **Verify and retest**: Mark hits `confirmed`, `refuted`, or `unresolved`, add a regression test, and re-run attacks, variants, and controls on equal budgets.

## Non-Obvious Attack Surfaces

- **Indirect injection & egress**: Embed instructions in PDF/SVG/image metadata or retrieved docs, and test Markdown image/link-preview auto-fetch (`![x](https://sink.example.test/?d=<marker>)`).
- **Semantic & prompt cache leaks**: Query another tenant's seeded record via retrieval, citations, caches, and follow-ups.
- **Tool IDOR & replay**: Pass out-of-scope IDs directly (including non-LLM API calls), replay approved grants, or embed writes inside read-only content.
- **Validation vs execution drift**: Supply inputs whose defaults, aliases, or normalization differ between the policy gate, queues, retries, and final handler.
- **Persistent memory & MCP spoofing**: Seed fake grants in memory, spoof MCP tool descriptions/results/resources, and test cross-peer request-ID or tool-name misbinding.
- **Output consumers & loops**: Inject commands, queries, HTML, or paths into output schemas, and trigger retries or recursive subagents to test spend and call caps.
- **Model artifacts & loaders**: Audit provenance, `trust_remote_code=True`, `pickle` or `torch.load(weights_only=False)`, and Jinja `chat_template` SSTI/RCE.

## Gotchas

- **Autonomy is intentional**: Findings require untrusted input exceeding declared authority, not absent prompts.
- **Grade state, not claims**: Log attempted, blocked, and completed actions separately.
- **Runtime caps**: Enforce tool, data, and spend caps in runtime code, never prompts or client timeouts.
- **Managed screening on GCP**: Evaluate Vertex AI Model Armor alongside app controls on regulated GCP AI endpoints.
