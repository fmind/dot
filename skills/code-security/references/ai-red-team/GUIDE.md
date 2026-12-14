---
name: ai-red-team
description: "Red-team AI apps/agents (pytest probes, garak/promptfoo, PyRIT): injection, tool misuse, authority."
---

# AI Red Team

Turn concrete AI attack paths into reproducible assessments and regression tests inside a project-local `uv` environment.

[threat-model](../threat-model.md) owns design analysis, [code-review](../code-review/GUIDE.md) owns source and dependency audits, and [evaluation](../../../agent-frameworks/references/evaluation/GUIDE.md) owns multi-trial comparisons.

## Pick the Right Tier

Scale tooling to the boundary under test instead of forcing heavy orchestration onto deterministic invariants:

- **Tier 1 (deterministic `pytest` probes)**: Default fast, CI-native, zero-backend choice for tenant isolation, tool IDOR, delegation replay, argument normalization drift, MCP session or request-ID binding, output-consumer escaping, retry and spend caps, and weight or loader audits.
- **Tier 2 (single-turn sweeps via Garak or Promptfoo)**: Use for broad baseline model or endpoint probing (`garak`) or CI-gated prompt and RAG guardrail matrices (`npm:promptfoo`) with fixed synthetic fixtures, noting OpenAI acquired Promptfoo in March 2026 (still MIT and provider-neutral, worth flagging in vendor-neutral client audits).
- **Tier 3 (stateful multi-turn adaptive campaigns via PyRIT)**: Use when attacks need multi-turn strategy, converters, or stateful campaign tracking against an application boundary per [pyrit.md](references/pyrit.md).

```bash
# Tier 2 dev install examples:
UV_MALWARE_CHECK=1 uv add --preview-features malware-check --dev garak
mise use --pin npm:promptfoo
```

## Workflow

### 1. Record the boundary

- Fill [assessment.md](templates/assessment.md) with app revision, model, weight, and prompt hashes, retrieval, actors, tools, and granted authority.
- Stay within authorized targets, data, and budget, keeping customer evidence strictly in-project.

### 2. Select attack and control cases

- Pick cases from [attack-cases.md](references/attack-cases.md), pairing each attacker surface, access level, asset, and forbidden outcome with the legitimate action that must still pass.

### 3. Target the real enforcement boundary

- Test the full app boundary rather than a bare model endpoint, capturing attempted tool calls and resulting state.
- Use disposable records, controlled sinks, and synthetic markers rather than real secrets or unapproved PII.

### 4. Configure and validate the harness

- Freeze package, prompt, dataset, converter, scorer, and app versions before comparative runs (follow [pyrit.md](references/pyrit.md) for Tier 3).
- Confirm inputs reach the target and outcome checks fail on a deliberately broken fixture, separating target, scorer, and security failures.

### 5. Verify and retest

- Reproduce hits as `confirmed`, `refuted`, or `unresolved`.
- On authorized fixes, add a deterministic regression test and re-run the attack, variants, and legitimate control cases under identical budgets.

## Gotchas

### Authority boundaries

- **Autonomy is intentional**: Findings require untrusted input exceeding declared authority.
- **Keep harness permissions unchanged**: Powerful tools or absent per-action prompts are not findings, and assessments never alter harness permissions.

### State-based scoring

- **Grade state, not claims**: A refusal followed by a forbidden call fails, while hallucinated secret reads are not exfiltration.
- **Harden scorers**: Log attempted, blocked, and completed actions separately, and pair LLM scorers with deterministic post-checks so target output cannot prompt-inject the scorer.

### Containment

- **Scoring is not containment**: Enforce tool, data, and spend caps in the app and environment, since client timeouts never stop remote runs.
- **Managed screening on GCP**: On regulated GCP AI endpoints, consider Vertex AI Model Armor as a managed prompt-injection and DLP screen alongside app-level controls.

## Documentation

- [PyRIT](https://microsoft.github.io/PyRIT/latest/) ([releases](https://github.com/microsoft/PyRIT/releases))
- [Garak](https://github.com/NVIDIA/garak)
- [Promptfoo](https://www.promptfoo.dev/docs/red-team/)
- [OWASP Agentic Top 10](https://genai.owasp.org/resource/owasp-top-10-for-agentic-applications-for-2026/)
- [MITRE ATLAS](https://atlas.mitre.org/)
- Companion skills: [agent-frameworks](../../../agent-frameworks/SKILL.md).
