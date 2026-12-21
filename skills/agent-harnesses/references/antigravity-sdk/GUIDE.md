---
name: antigravity-sdk
description: "Python SDK orchestration, policy, subagents, and lifecycle."
---

# Antigravity SDK

Embed the local Antigravity harness with `google-antigravity` when harness capabilities pay off.

[google-adk](../../../agent-frameworks/references/google-adk.md) remains the default agent framework, and [python/foundation](../../../python/references/foundation/GUIDE.md) owns project setup.

## Workflow

### 1. Inspect without importing

- Check installed metadata and read `.venv` source before coding, since importing runs package code.
- Keep the local SDK distinct from the `agy` CLI.

```bash
uv pip show google-antigravity
```

### 2. Authenticate safely

- Default to GCP Agent Platform with ADC per [agent-frameworks](../../../agent-frameworks/SKILL.md).
- Follow [sdk-usage.md](references/sdk-usage.md) for version pins, billing, and explicit API keys, or [local-models.md](references/local-models.md) for local and OpenAI-compatible models.

### 3. Bound the run

- Set explicit tools, policies, token and call budgets, subagent roster and depth, and output schemas.
- Enforce side-effect gates directly inside custom tools.

### 4. Minimize topology

- Adapt [orchestrator.py](templates/orchestrator.py) (`gemini-4-hydrogen`, `global`, high thinking, metadata-only logging) only when isolated workers genuinely help.

### 5. Verify against fakes first

- Test against local fakes before authorized live runs, recording calls, denials, errors, usage, and `stop_reason`.

## Gotchas

### Tools and behavior

- **Prefer explicit tool allowlists over `BuiltinTools.read_only()`**: `read_only()` includes `SCHEDULE` and drops `INVOKE_SUBAGENT`; list only required read tools (such as `[VIEW_FILE, FINISH]`), explicitly deny `READ_URL_CONTENT` when offline, and append `types.BuiltinTools.INVOKE_SUBAGENT` when delegating.
- **Autonomous defaults**: `AgentBehavior.AUTONOMOUS` enables `schedule`, `run_workflow`, and `manage_task` while omitting `ask_question`.
- **Two products, one name**: `google-antigravity` runs locally, whereas Gemini Interactions API `antigravity-preview-*` runs in a hosted Google sandbox with separate billing and config.

### Policies

- **Avoid `policy.safe_defaults(handler)` unattended**: It requires an interactive write handler, so compose explicit `allow`, `deny`, and `workspace_only` rules instead.
- **Default policy allows writes**: `LocalAgentConfig`, `LiteRTAgentConfig`, and `LocalOpenAIAgentConfig` (even `.lightweight()`) default to [`confirm_run_command()`](references/sdk-usage.md#3-bound-the-run), blocking shell commands while allowing file writes (`Agent` raises `ValueError` only on empty `policies=[]` with no decide hook).

## Official Skills

- Select only needed `Google-Antigravity/antigravity-sdk-python` skills per [vendor-skill policy](../vendor-skills.md).

## Documentation

- [SDK overview](https://antigravity.google/docs/sdk/overview/)
- [Personas](https://antigravity.google/docs/sdk/personas/)
- [Tools and skills](https://antigravity.google/docs/sdk/tools/)
- [MCP](https://antigravity.google/docs/sdk/mcp/)
- [Subagents](https://antigravity.google/docs/sdk/subagents/)
- [Policies](https://antigravity.google/docs/sdk/policies/)
- [Structured output](https://antigravity.google/docs/sdk/structured-output/)
- [Lifecycle](https://antigravity.google/docs/sdk/lifecycle/)
- [Local models](https://antigravity.google/docs/sdk/local-models/)
- [antigravity-sdk-python](https://github.com/Google-Antigravity/antigravity-sdk-python) ([skills](https://github.com/Google-Antigravity/antigravity-sdk-python/tree/main/skills))
- [Gemini API pricing](https://aistudio.google.com/docs/pricing)
- [PyPI releases](https://pypi.org/project/google-antigravity/)
- [SDK changelog](https://antigravity.google/docs/changelog) (`## Antigravity SDK`)
- Companion skills: [python/foundation](../../../python/references/foundation/GUIDE.md), [google-adk](../../../agent-frameworks/references/google-adk.md), [mcp-setup](../mcp-setup.md), [agent-frameworks](../../../agent-frameworks/SKILL.md), [observability](../../../python/references/observability.md).
