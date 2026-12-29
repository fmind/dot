---
name: antigravity-sdk
description: "Guardrails for google-antigravity Python SDK auth, policies, local models, and official skills."
---

# Antigravity SDK Guardrails

Use `google-antigravity` only when the embedded local harness pays off over [google-adk](google-adk/GUIDE.md).

Project setup lives in [python/foundation](../../python/references/foundation/GUIDE.md), and `agy` CLI stays separate.

## Auth and Billing

- **Never bills subscription**: SDK runs bill GCP or the Gemini Developer API, never the Antigravity subscription.
- **Default to ADC**: Run `dot login gcp` and construct `LocalAgentConfig(vertex=True, project=..., location=...)` with `VertexEndpoint` so ambient keys cannot switch backends.
- **Two products, one name**: `google-antigravity` runs locally, while Gemini Interactions API hosted sandboxes bill and configure separately.
- **Inspect before importing**: Read installed metadata via `uv pip show google-antigravity` and inspect `.venv` source before coding.

## Tools, Policies, and Budgets

- **Avoid `BuiltinTools.read_only()`**: It includes `SCHEDULE` and omits `INVOKE_SUBAGENT`, so list explicit read allowlists instead.
- **Avoid unattended `policy.safe_defaults()`**: Default configs allow file writes and prompt on shell commands, so compose explicit `allow`, `deny`, and `workspace_only` rules under `deny_all()`.
- **Static subagents and bounds**: Prefer named `SubagentConfig` roles, pair `BudgetConfig` with `asyncio.timeout`, drain `structured_output()` before checking `stop_reason`, and log metadata only.
- **No silent errors**: Audit tool errors without masking failures, and test against local fakes before authorized live runs.

## Local and OpenAI-Compatible Models

- **Check headroom first**: Run `dot doctor --headroom` before pulling local LiteRT checkpoints and expand `~` manually on paths.
- **Authenticate remote endpoints**: Confirm whether `LocalOpenAIAgentConfig` exposes `api_key`, fronting remote servers with a loopback proxy that injects credentials via `dot secret`.

## Official Skills

- Vet and install only needed skills from [Google-Antigravity/antigravity-sdk-python](https://github.com/Google-Antigravity/antigravity-sdk-python) per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).

## Documentation

- [SDK overview](https://antigravity.google/docs/sdk/overview/)
- [Tools, subagents, and policies](https://antigravity.google/docs/sdk/policies/)
- [Local models](https://antigravity.google/docs/sdk/local-models/)
- [mcp-setup](../../agent-harnesses/references/mcp-setup.md)
