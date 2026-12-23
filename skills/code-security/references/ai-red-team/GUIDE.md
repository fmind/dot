---
name: ai-red-team
description: "Red-team AI apps/agents (Go/pytest probes, garak/promptfoo, PyRIT): injection, tool misuse, authority."
---

# AI Red Team

Turn concrete AI attack paths into reproducible assessments and regression tests inside a project-local Go or `uv` environment.

[threat-model](../threat-model.md) owns design analysis.

[code-review](../code-review/GUIDE.md) owns source and dependency audits, and [evaluation](../../../agent-frameworks/references/evaluation/GUIDE.md) owns multi-trial comparisons.

## Pick the right tier

Scale tooling to the boundary under test instead of forcing heavy orchestration onto deterministic invariants.

### Tiers

- **Tier 1 (Go `testing` or `pytest` probes)**: Default CI-native choice for tenant isolation, tool IDOR, delegation replay, argument drift, MCP binding, escaping, spend caps, and loader audits.
- **Tier 2 (single-turn sweeps)**: Use Garak for baseline model probing or Promptfoo (`npm:promptfoo`) for CI-gated prompt and RAG guardrail matrices on synthetic fixtures.
- **Tier 3 (adaptive multi-turn campaigns)**: Use PyRIT when attacks require multi-turn strategy, converters, or stateful campaign tracking per [pyrit.md](references/pyrit.md).

### Vendor note

- **Promptfoo ownership**: OpenAI acquired Promptfoo, so flag it during vendor-neutral client audits even though it remains MIT and provider-neutral.

```bash
# Tier 2 dev install examples:
uv add --dev garak
mise use --pin npm:promptfoo
```

## Workflow

### 1. Record the boundary

- Fill [assessment.md](templates/assessment.md) with app revision, model, weight, and prompt hashes, retrieval, actors, tools, and granted authority.
- Stay within authorized targets, data, and budget, keeping customer evidence strictly in-project.

### 2. Select attack and control cases

- Pick cases from [attack-cases.md](references/attack-cases.md), pairing each forbidden outcome with the legitimate action that must still pass.

### 3. Target the real enforcement boundary

- Test the full app boundary rather than a bare model endpoint, capturing attempted tool calls and resulting state.
- Use disposable records, controlled sinks, and synthetic markers rather than real secrets or unapproved PII.

### 4. Configure and validate the harness

- Freeze package, prompt, dataset, converter, scorer, and app versions before comparative runs, following [pyrit.md](references/pyrit.md) for Tier 3.
- Confirm inputs reach the target and checks fail on a deliberately broken fixture to separate target, scorer, and security failures.

### 5. Verify and retest

- Reproduce hits as `confirmed`, `refuted`, or `unresolved`.
- On authorized fixes, add a deterministic regression test and re-run attacks, variants, and controls under identical budgets.

## Gotchas

### Authority boundaries

- **Autonomy is intentional**: Findings require untrusted input exceeding declared authority.
- **Keep harness permissions unchanged**: Powerful tools or absent per-action prompts are not findings, and assessments never alter harness permissions.

### State-based scoring

- **Grade state, not claims**: A refusal followed by a forbidden call fails, while hallucinated secret reads are not exfiltration.
- **Harden scorers**: Log attempted, blocked, and completed actions separately, and pair LLM scorers with deterministic post-checks against prompt injection.

### Containment

- **Scoring is not containment**: Enforce tool, data, and spend caps in the app and environment because client timeouts never stop remote runs.
- **Managed screening on GCP**: Evaluate Vertex AI Model Armor alongside app-level controls on regulated GCP AI endpoints.

## Documentation

- [PyRIT](https://microsoft.github.io/PyRIT/latest/)
- [PyRIT releases](https://github.com/microsoft/PyRIT/releases)
- [Garak](https://github.com/NVIDIA/garak)
- [Promptfoo](https://www.promptfoo.dev/docs/red-team/)
- [OWASP Agentic Top 10](https://genai.owasp.org/resource/owasp-top-10-for-agentic-applications-for-2026/)
- [MITRE ATLAS](https://atlas.mitre.org/)
- [agent-frameworks](../../../agent-frameworks/SKILL.md)
