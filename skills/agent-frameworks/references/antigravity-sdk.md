---
name: antigravity-sdk
description: "Guardrails for google-antigravity Python SDK auth, policies, local models, and official skills."
---

# Antigravity SDK Guardrails

Use `google-antigravity` only when the embedded local harness pays off over [google-adk](google-adk/GUIDE.md).

Project setup lives in [python/foundation](../../python/references/foundation/GUIDE.md), and `agy` CLI stays separate.

Docs: [overview](https://antigravity.google/docs/sdk/overview/), [policies](https://antigravity.google/docs/sdk/policies/), [local models](https://antigravity.google/docs/sdk/local-models/).

## Auth and Billing

- **Never bills subscription**: SDK runs bill GCP or the Gemini Developer API, never the Antigravity subscription.
- **Default to ADC**: Run `dot login gcp` and pass `LocalAgentConfig(vertex=True, ...)` with `VertexEndpoint` so ambient keys cannot switch backends.
- **Two products, one name**: `google-antigravity` runs locally, while Gemini Interactions API hosted sandboxes bill and configure separately.
- **Inspect before importing**: Read installed metadata via `uv pip show google-antigravity` and inspect `.venv` source before coding.

## Tools, Policies, and Budgets

- **Avoid `BuiltinTools.read_only()`**: It includes `SCHEDULE` and omits `INVOKE_SUBAGENT`, so list explicit read allowlists instead.
- **Avoid unattended `policy.safe_defaults()`**: Default configs allow file writes and prompt on shell commands, so compose explicit rules under `deny_all()`.
- **Static subagents and bounds**: Prefer named `SubagentConfig` roles, pair `BudgetConfig` with `asyncio.timeout`, and log metadata only.
- **Drain outputs first**: Read `structured_output()` before checking `stop_reason` so final responses are not dropped.
- **No silent errors**: Audit tool errors without masking failures, and test against local fakes before authorized live runs.

## Local and OpenAI-Compatible Models

- **Check headroom first**: Run `dot doctor --headroom` before pulling local LiteRT checkpoints and expand `~` manually on paths.
- **Remote endpoints**: Confirm whether `LocalOpenAIAgentConfig` exposes `api_key`, fronting remote servers with a loopback proxy using `dot secret`.
- **Upstream skills**: Vet only needed skills from [antigravity-sdk-python](https://github.com/Google-Antigravity/antigravity-sdk-python) per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).
