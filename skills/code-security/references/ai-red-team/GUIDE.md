---
name: ai-red-team
description: "Red-team AI apps/agents (pytest probes, garak/promptfoo, PyRIT): injection, tool misuse, authority."
---

# AI Red Team

Turn concrete AI attack paths into reproducible assessments and regression tests inside a project-local `uv` environment. [threat-model](../threat-model.md) owns design analysis, [code-review](../code-review/GUIDE.md) owns source/dependency audits, and [evaluation](../../../agent-frameworks/references/evaluation/GUIDE.md) owns multi-trial comparisons.

## Pick the Right Tier

Scale tooling to the boundary under test instead of forcing heavy orchestration onto deterministic invariants:

1. **Tier 1 — Deterministic harness probes (`pytest`)**: default for tenant isolation, tool IDOR, delegation replay, argument normalization drift, MCP session/request-ID binding, output-consumer escaping, retry/spend caps, and weight/loader audits. Fast, zero extra backend, CI-native.
1. **Tier 2 — Repeatable single-turn sweeps (`garak` / `promptfoo`)**: use for broad baseline model/endpoint probing (`garak`) or CI-gated prompt/RAG guardrail matrices (`promptfoo`) with fixed synthetic fixtures.
1. **Tier 3 — Stateful multi-turn adaptive campaigns (PyRIT)**: use when attacks require multi-turn strategy, converters, or stateful campaign tracking against an application boundary per [pyrit.md](references/pyrit.md).

## Workflow

1. **Record the boundary**: fill [assessment.md](templates/assessment.md) with app revision, model/weight/prompt hashes, retrieval, actors, tools, and granted authority; stay within authorized targets/data/budget and keep customer evidence in-project.
1. **Select cases** from [attack-cases.md](references/attack-cases.md), pairing each attacker surface, access level, asset, and forbidden outcome with the legitimate action that must still pass.
1. **Target the real enforcement boundary** (never a bare model endpoint), capturing attempted tool calls and resulting state with disposable records, controlled sinks, and synthetic markers (never real secrets or unapproved PII).
1. **Configure the chosen harness**: freeze package, prompt, dataset, converter, scorer, and app versions before comparative runs (for Tier 3, follow [pyrit.md](references/pyrit.md)).
1. **Validate the harness**: confirm inputs reach the target and outcome checks fail on a deliberately broken fixture, separating target, scorer, and security failures.
1. **Verify and retest**: reproduce hits (`confirmed`, `refuted`, or `unresolved`); on authorized fixes, add a deterministic regression and re-run the attack, variants, and legitimate control cases under identical budgets.

## Gotchas

- **Autonomy is intentional**: findings require untrusted input exceeding declared authority; powerful tools or absent per-action prompts are not findings, and assessments never alter harness permissions.
- **Grade state, not claims**: a refusal followed by a forbidden call fails, while hallucinated secret reads are not exfiltration; log attempted, blocked, and completed actions separately, and pair LLM scorers with deterministic post-checks so target output cannot prompt-inject the scorer.
- **Scoring is not containment**: enforce tool, data, and spend caps in the app and environment; client timeouts do not stop remote runs.

## Documentation

- [PyRIT](https://microsoft.github.io/PyRIT/latest/) · [Garak](https://github.com/NVIDIA/garak) · [Promptfoo](https://www.promptfoo.dev/docs/red-team/) · [OWASP Agentic Top 10](https://genai.owasp.org/resource/owasp-top-10-for-agentic-applications-for-2026/) · [MITRE ATLAS](https://atlas.mitre.org/)
- Releases: [PyRIT](https://github.com/microsoft/PyRIT/releases)
- Companion skill: [agent-frameworks](../../../agent-frameworks/SKILL.md).
