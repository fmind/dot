---
name: acp
description: "ACP editor-agent sessions, capability negotiation, streaming, and permission handling."
---

# Agent Client Protocol

Connect an editor or client frontend to an agent process via Agent Client Protocol (confirm the spec if another product reuses `ACP`).

## Workflow

### 1. Pin the Python SDK

- Check peer protocol versions and install `agent-client-protocol` (`agentclientprotocol/python-sdk`) per [agent-frameworks](../SKILL.md#workflow).
- Avoid older `1.0.x` releases that drop `system_prompt` and `config_options` on the wire, hang concurrent `send()`, or break stateless MCP-over-ACP.

### 2. Use SDK bases and negotiate capabilities

- Adapt official client and echo-agent examples using async base classes and generated `acp.schema` models rather than raw JSON-RPC dicts.
- Open a session before prompting, handling streamed updates, tool calls, cancellations, and permission prompts bounded by the user's authority.

### 3. Isolate stdio and subprocesses

- Reserve stdout for protocol frames and route all logs to stderr.
- Spawn only approved executables with explicit argv, cwd, and env, tearing them down on completion, cancel, or error.

### 4. Test deterministically

- Cover normal turns, denied permissions, cancellation, unexpected child exit, and only advertised optional capabilities.

## Boundaries

- **Default to stdio**: Adopt remote transport extras only when both peers require them and the locked SDK's security posture is verified.
- **Keep protocols distinct**: ACP neither replaces A2A tasks nor wraps MCP tool servers into editor agents without a real interop need.
- **Skip contributor files**: `agentclientprotocol` contributor `AGENTS.md` is not a consumer skill, so use SDK docs and examples instead.

## Documentation

- [Protocol architecture](https://agentclientprotocol.com/get-started/architecture)
- [Official Python library](https://agentclientprotocol.com/libraries/python)
- [Python SDK and examples](https://github.com/agentclientprotocol/python-sdk)
- [SDK releases](https://github.com/agentclientprotocol/python-sdk/releases)
- [SDK documentation](https://agentclientprotocol.github.io/python-sdk/)
