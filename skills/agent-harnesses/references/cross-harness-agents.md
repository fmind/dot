---
name: cross-harness-agents
description: "Decide when a custom agent role pays off, write per-host definitions, and verify discovery."
---

# Cross-harness agents

Hosts share no native custom-agent format ([supagents](https://github.com/fmind/supagents)).

Keep producers dynamic with built-in subagents and matching [skills](../../skillify/SKILL.md).

Reserve static roles compiled via `supagents` (`.agents/supagents/<role>.md`) for clean-context, read-only adversarial reviewers per [subagent](../../subagent/SKILL.md).

## Native definitions

| Host        | Personal                            | Project                          | Invoke or inspect                            |
| ----------- | ----------------------------------- | -------------------------------- | -------------------------------------------- |
| Antigravity | `~/.gemini/config/agents/<role>.md` | `.agents/agents/<role>.md`       | `agy agent`, `agy --agent <role>`, `/agents` |
| Copilot     | `~/.copilot/agents/<role>.agent.md` | `.github/agents/<role>.agent.md` | `/agent`, `copilot --agent <role>`           |
| Pi          | `~/.pi/agent/agents/<role>.md`      | `.pi/agents/<role>.md`           | `subagent` tool (`fmind/pi-extensions`)      |

All three use YAML frontmatter plus Markdown, and Antigravity also discovers `.agents/agents/<role>/agent.md`.

Headless `agy` review flags, preflight, and fact-check sandboxing live in [headless-review](headless-review.md).

## Permission limits

### Antigravity

- **Paths**: `read_file(...)` matches exact paths and recursive absolute dirs (canonicalizing symlinks and `file:///` URIs), never wildcards.
- Relative paths match the workspace root only.
- **Flags**: Set `subagent: true`, `mainAgent: true` for `agy --agent` (or `false` if subagent-only).
- Default `model: flash`, overriding to `inherit` on `fmind-review-{code,design,security}`.
- Also set `excludeDefaultComponents: true`, `inheritCustomizations: false`, `inheritMcp: false`, and `commandExecutionPolicy: "off"`.
- **Models**: Frontmatter `model:` accepts only `inherit`, `flash`, `flash_lite`, or `pro` (verify live mappings via `agy models`).
- It drops literal IDs and `effort:`, blocks `Model=`, and `agy --agent` ignores frontmatter `model:` (see [headless-review](headless-review.md)).
- **Tools**: Explicit `tools` replaces `init.tools` defaults (`list_dir`, `find_by_name`, `grep_search`, and `read_url_content` are deprecated no-ops).
- It binds `view_file` to `read_file`, `finish`, `manage_task`, `send_message`, and `search_web` on `_reviewer_web`.
- **Stripped defaults**: With `excludeDefaultComponents: true`, pass absolute paths, diffs, bounded manifests, gate logs, and renders.

### Copilot

- **Deny and sandbox**: `--deny-tool` globs (`read(path?)`, `write(path?)`, `shell(...)`) override `--allow-all` and `--yolo` per [copilot](copilot.md#permissions-and-sandboxing).
- **Allowlist**: Limit `tools` to `[read, search]` (no `web`, `execute`, `edit`, `agent`, or MCP) because `web` plus `COPILOT_ALLOW_ALL=1` permits local reads and egress.
- **Isolation**: Set `strict-tools-list: true` and `include-custom-instructions: false` on reviewers so subagents stay confined to read-only tools and clean context.
- **External links**: Log unverified live URLs under `UNVERIFIED`.

### Pi

- **Allowlist**: Limit reviewers to `tools: [read, grep, find, ls]` with `thinking: medium` (`high` on `code`, `design`, `security`).
- Keep `research` without `web_fetch`.
- **Isolation**: Run `pi --mode json -p --no-session --no-approve --exclude-tools subagent --no-mcp` for optional `subagent` workers.
- Pass `--tools <list>`, `--append-system-prompt <file>`, and `--no-context-files` when untrusted.
- **Trust**: Defaults to `agentScope: "user"`, treats project agents without `tools:` as read-only, and requires SHA-256-cached interactive approval for `.pi/agents/`.

### Shadowing

- **Project overrides**: `.agents/agents/`, `.github/agents/`, or `.pi/agents/` shadows globals.
- Run `dot context --check` and [headless-review](headless-review.md) preflight on untrusted repos.
