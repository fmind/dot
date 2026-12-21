# Antigravity SDK Setup and Configuration

## 1. Install and Authenticate

[`orchestrator.py`](../templates/orchestrator.py) pins `google-antigravity==0.1.24` (bundles a harness binary, SDK default model `gemini-4-hydrogen`, optional `ThinkingLevel.EXTRA_HIGH` -> `xhigh`) on Python 3.14 via PEP 723 with `ThinkingLevel.HIGH`. Treat warnings as errors in project runs/tests and never silence upstream deprecations.

```bash
uv add google-antigravity==0.1.24
export GOOGLE_CLOUD_PROJECT=<project-id>  # optional: ANTIGRAVITY_MODEL, GOOGLE_CLOUD_LOCATION
uv run orchestrator.py <workspace>
```

**SDK runs bill GCP or Gemini API, never the Antigravity subscription.** Default to ADC (`dot login gcp` / [google-genai](../../../../agent-frameworks/references/google-genai.md)) via `LocalAgentConfig(vertex=True, project=..., location=...)` + `VertexEndpoint` (high thinking) so exported keys cannot switch backends. When Developer API is explicitly requested, pass a scoped key to `LocalAgentConfig(vertex=False, api_key=...)` via `with-secret` ([dot-cli](../../../../dot-cli/references/authentication.md#scoped-credentials)) or secret manager (native fallback `GEMINI_API_KEY`). Never export keys globally, commit them, or fall back from ADC errors.

## 2. Orchestrate

- **Static over dynamic subagents**: prefer named `types.SubagentConfig` roles. `CapabilitiesConfig(enable_subagents=True)` self-clones with the parent's full toolset (`BuiltinTools.START_SUBAGENT` is deprecated for `INVOKE_SUBAGENT`).
- **Subagent-scoped tools** (0.1.15+):
  - Functions in `SubagentConfig(tools=[...])` expose only to that subagent without registering on the root (contrary to older docs; duplicate names across callables raise `ValueError`).
  - Custom tools (0.1.24+) can return SDK media (`Image`, `Audio`, `Video`, `Document`) or Pydantic models directly.
  - `SubagentConfig.capabilities` defaults to read-only built-ins, and `model=` overrides the model.
- **Typed results**: drain `raw = await response.structured_output()` before checking `response.stop_reason`, then validate (`None` when missing, and 0.1.24+ snapshots per turn) via `Model.model_validate(raw)`.
- **Resume**: set `conversation_id` (>=32 alphanumeric/hyphen chars, no underscores), `session_continuation_mode` (`CREATE_ONLY`, `CREATE_OR_RESUME`, `RESUME`), and `save_dir`.
- **Cancellation (`0.1.24+`)**: `asyncio.CancelledError` reaps subprocesses/transports and surfaces non-zero teardown exits as `AntigravityExecutionError`.

## 3. Bound the Run

- **Policies gate tools**:
  - Use `policy.allow`, `deny`, `ask_user`, `workspace_only`, `allow_all`, and `deny_all` (tool-specific rules beat wildcards); under `deny_all()`, explicitly `allow("<function_name>")` each custom tool (verified 0.1.20).
  - Default `confirm_run_command()` (0.1.23–0.1.24) blocks shell commands only, and `ToolCall.canonical_path` (0.1.24+) normalizes `.`/`..` segments against traversal bypasses.
- **Budgets gate volume**:
  - Set `types.BudgetConfig(max_model_calls, max_tool_calls, max_input_tokens, max_output_tokens, max_total_tokens)` (`BudgetScope.FORWARD_LOOKING` counts post-resume spend only) alongside an `asyncio.timeout` deadline.
  - Any `response.stop_reason` besides `UNSPECIFIED` (`MAX_*_EXCEEDED`, `QUOTA_EXHAUSTED`) means early termination.
- **Side effects and telemetry**:
  - `RunCommandConfig` controls command timeout (600s default), `enable_daemons` (off), and `enable_sandbox` (off, warning if unsupported); omit `BuiltinTools.SCHEDULE` unless persistent timers belong.
  - `CompactionConfig(token_threshold=...)` and `tool_output_truncation_config` bound context.
  - Track `response.usage_metadata.total_token_count` and audit hooks ([observability](../../../../python/references/observability.md)), and never mask audit failures in `on_tool_error`.

## 4. Extend

- **Skills & MCP**: pass expanded paths (`skills_paths=[str(pathlib.Path("~/.agents/skills").expanduser())]`) for required skills only. Wire MCP per [mcp-setup](../../mcp-setup.md).
- **Presets**: `.lightweight()` trims tools/prompts/subagents for small models. `.eval()` enables daemons + `allow_all()`, so confine it to disposable workspaces.
- **Local & self-hosted models**: see [local-models.md](local-models.md).
