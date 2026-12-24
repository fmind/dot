---
name: cross-harness-agents
description: "Decide when a custom agent role pays off, write per-host definitions, and verify discovery."
---

# Cross-harness agents

Hosts share no native custom-agent format.

Keep content producers dynamic with built-in subagents and matching [skills](../../skillify/SKILL.md).

Reserve static roles compiled via `supagents` (`.agents/supagents/<role>.md`) for clean-context, read-only adversarial reviewers per [subagent](../../subagent/SKILL.md).

## Native definitions

| Host        | Personal                            | Project                          | Invoke or inspect                            |
| ----------- | ----------------------------------- | -------------------------------- | -------------------------------------------- |
| Antigravity | `~/.gemini/config/agents/<role>.md` | `.agents/agents/<role>.md`       | `agy agent`, `agy --agent <role>`, `/agents` |
| Copilot     | `~/.copilot/agents/<role>.agent.md` | `.github/agents/<role>.agent.md` | `/agent`, `copilot --agent <role>`           |
| Pi          | `~/.pi/agent/agents/<role>.md`      | `.pi/agents/<role>.md`           | `subagent` tool (`fmind/pi-extensions`)      |

All three use YAML frontmatter plus Markdown, and Antigravity also discovers `.agents/agents/<role>/agent.md`.

For headless `agy`, pass `--model <model> --effort medium` (or `high`, reserving a step-up model or `xhigh` for release gates) with `SKILL.md` paths, diffs, and bounded manifests.

## Permission limits

### Antigravity

- **Paths**: `read_file(...)` matches exact paths and recursive absolute dirs (canonicalizing symlinks and `file:///` URIs), never wildcards, and relative names match workspace root only.
- **Flags**: Set `subagent: true`, `mainAgent: false` if subagent-only, and `model: flash` by default (overridden to `inherit` on `fmind-review-{code,design,security}`).
- Also set `excludeDefaultComponents: true`, `inheritCustomizations: false`, `inheritMcp: false`, and `commandExecutionPolicy: "off"`.
- **Models**: Frontmatter `model:` accepts only `inherit`, `flash`, `flash_lite`, or `pro` (verify live mappings via `agy models`).
- It drops literal IDs and `effort:`, blocks `Model=`, and `agy --agent` requires `--model`.
- **Tools**: Explicit `tools` replaces `init.tools` defaults (`list_dir`, `find_by_name`, `grep_search`, and `read_url_content` are deprecated no-ops).
- It binds `view_file` to `read_file`, `finish`, `manage_task`, `send_message`, and `search_web` on `_reviewer_web`.
- **Stripped defaults**: With `excludeDefaultComponents: true`, pass absolute paths, diffs, bounded manifests, gate logs, and renders.

### Copilot

- **Deny and sandbox**: `--deny-tool` globs (`read(path?)`, `write(path?)`, `shell(...)`) override `--allow-all` and `--yolo`, paired with `--deny-url`, `--disallow-temp-dir`, and `--sandbox`.
- **Allowlist**: Limit `tools` to `[read, search]` on `_reviewer` and `_reviewer_web` (no `web`, `execute`, `edit`, `agent`, or MCP) because `web` plus `COPILOT_ALLOW_ALL=1` permits local reads and egress.
- **External links**: Log unverified live URLs under `UNVERIFIED`.

### Pi

- **Allowlist**: Limit reviewers to `tools: [read, grep, find, ls]` on `_reviewer` and `_reviewer_web`, keeping `research` without `web_fetch`.
- **Isolation**: Optional `subagent` runs `pi --mode json -p --no-session --no-approve --exclude-tools subagent --no-mcp` with `--tools <list>`, `--append-system-prompt <file>`, and `--no-context-files` when untrusted.
- **Trust**: Defaults to `agentScope: "user"`, treats project agents without `tools:` as read-only, and requires SHA-256-cached interactive approval for `.pi/agents/`.

### Shadowing and isolation

- **Shadowing**: Project `.agents/agents/`, `.github/agents/`, or `.pi/agents/` shadows globals, so run `dot context --check` and [headless-review](headless-review/GUIDE.md) preflight on untrusted repos.
- **Fact-checks**: Pair `--sandbox --settings '{"allowNonWorkspaceAccess":false}'` with `--disable-slash-commands`.
- Run `fmind-review-factcheck` in `/var/tmp/<sandbox>` with sanitized extracts and loopback `read_url` denies.

## Documentation

- [fmind/supagents](https://github.com/fmind/supagents)
- [Anthropic multi-agent research](https://www.anthropic.com/research/multi-agent-research-system)
- [Cognition multi-agent notes](https://cognition.com/blog/multi-agents-working)
- [subagent](../../subagent/SKILL.md)
- [headless-review](headless-review/GUIDE.md)
