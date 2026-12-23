# Antigravity SDK Setup and Configuration

## 1. Install and Authenticate

### Install

- [`orchestrator.py`](../templates/orchestrator.py) pins `google-antigravity` via PEP 723 with bundled harness binary and `ThinkingLevel.HIGH` (optional `ThinkingLevel.EXTRA_HIGH` maps to `xhigh`).
- Treat warnings as errors in project runs and tests without silencing upstream deprecations.

```bash
uv add 'google-antigravity==<version>'
export GOOGLE_CLOUD_PROJECT=<project-id> ANTIGRAVITY_MODEL=<model-id>  # optional: GOOGLE_CLOUD_LOCATION
uv run orchestrator.py <workspace>
```

### Billing and auth

- **Never bills subscription**: SDK runs bill GCP or the Gemini API, never the Antigravity subscription.
- **Default to ADC**: Authenticate via `dot login gcp` per [google-genai](../../../../agent-frameworks/references/google-genai.md) using `LocalAgentConfig(vertex=True, project=..., location=...)` with `VertexEndpoint` so exported keys cannot switch backends.
- **Explicit Developer API**: Pass a scoped key via `with-secret` per [dot-cli](../../../../dot-cli/references/authentication.md#scoped-credentials) to `LocalAgentConfig(vertex=False, api_key=...)`, and never export keys globally, commit them, or fall back from ADC errors.

## 2. Orchestrate

### Subagents

- **Static roles over self-cloning**: Prefer named `types.SubagentConfig` roles because `CapabilitiesConfig(enable_subagents=True)` clones the parent's full toolset (`BuiltinTools.START_SUBAGENT` is deprecated for `INVOKE_SUBAGENT`).
- **Scoped tools**: Functions in `SubagentConfig(tools=[...])` expose only to that subagent without registering on the root, and duplicate names across callables raise `ValueError`.
- **Media and defaults**: Custom tools can return SDK media (`Image`, `Audio`, `Video`, `Document`) or Pydantic models directly, `SubagentConfig.capabilities` defaults to read-only built-ins, and `model=` overrides the model.

### Results, resume, and cancellation

- **Typed results**: Drain `raw = await response.structured_output()` before checking `response.stop_reason`, then validate via `Model.model_validate(raw)` because the SDK snapshots per turn and returns `None` when missing.
- **Resume**: Set `conversation_id` with at least 32 alphanumeric or hyphen chars and no underscores, `session_continuation_mode` (`CREATE_ONLY`, `CREATE_OR_RESUME`, or `RESUME`), and `save_dir`.
- **Cancellation**: `asyncio.CancelledError` reaps subprocesses and transports, surfacing non-zero teardown exits as `AntigravityExecutionError`.

## 3. Bound the Run

### Policies

- **Explicit allow and deny**: Use `policy.allow`, `deny`, `ask_user`, `workspace_only`, `allow_all`, and `deny_all` where tool-specific rules beat wildcards.
- **Under `deny_all()`**: Explicitly `allow("<function_name>")` each custom tool.
- **Default guard**: Default `confirm_run_command()` blocks shell commands only, and `ToolCall.canonical_path` normalizes `.` and `..` segments against traversal bypasses.

### Budgets

- **Token and call caps**: Set `types.BudgetConfig` with `max_model_calls`, `max_tool_calls`, `max_input_tokens`, `max_output_tokens`, and `max_total_tokens` alongside an `asyncio.timeout` deadline (`BudgetScope.FORWARD_LOOKING` counts post-resume spend only).
- **Early stops**: Treat any `response.stop_reason` besides `UNSPECIFIED` as early termination.

### Side effects and telemetry

- **Command limits**: `RunCommandConfig` defaults command timeout to 600s, disables daemons and sandboxing by default, and warns when sandboxing is unsupported.
- **Timers and context**: Omit `BuiltinTools.SCHEDULE` unless persistent timers belong, and bound context via `CompactionConfig(token_threshold=...)` and `tool_output_truncation_config`.
- **Audit telemetry**: Track `response.usage_metadata.total_token_count` and audit hooks per [observability](../../../../python/references/observability.md) without masking audit failures in `on_tool_error`.

## 4. Extend

- **Skills and MCP**: Pass expanded `skills_paths` for required skills only and wire MCP per [mcp-setup](../../mcp-setup.md).
- **Presets**: `.lightweight()` trims tools, prompts, and subagents for small models, whereas `.eval()` enables daemons plus `allow_all()` and belongs only in disposable workspaces.
- **Local models**: See [local-models.md](local-models.md) for local and self-hosted backends.
