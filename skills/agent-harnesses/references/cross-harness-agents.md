---
name: cross-harness-agents
description: "Decide when a custom agent role pays off, write per-host definitions, and verify discovery."
---

# Cross-harness agents

Hosts share no native custom-agent format. Keep content producers dynamic by spawning built-in subagents on demand with matching [skills](../../skillify/SKILL.md) so the coordinator keeps full flexibility. Reserve static named roles compiled via [`supagents`](https://github.com/fmind/agent-supagents) (`.agents/supagents/<role>.md`, or native host files when single-harness) for clean-context, read-only adversarial reviewers ([subagent](../../subagent/SKILL.md), [Anthropic](https://www.anthropic.com/research/multi-agent-research-system), [Cognition](https://cognition.com/blog/multi-agents-working)).

## Native definitions

| Host        | Personal profile                    | Project profile                  | Invoke or inspect                                          |
| ----------- | ----------------------------------- | -------------------------------- | ---------------------------------------------------------- |
| Antigravity | `~/.gemini/config/agents/<role>.md` | `.agents/agents/<role>.md`       | `agy agent` (global only), `agy --agent <role>`, `/agents` |
| Copilot     | `~/.copilot/agents/<role>.agent.md` | `.github/agents/<role>.agent.md` | `/agent`, `copilot --agent <role>`                         |
| Pi          | `~/.pi/agent/agents/<role>.md`      | `.pi/agents/<role>.md`           | `subagent` tool (`fmind/pi-extensions`)                    |

All three use YAML frontmatter plus a Markdown body (Antigravity also discovers `.agents/agents/<role>/agent.md`). For headless `agy`, pass `--model gemini-4-hydrogen --effort medium` (or `high`, reserving `gemini-4-neon-high`/`xhigh` for major release gates) and supply `SKILL.md` paths alongside pre-captured diffs and bounded file manifests.

## Permission limits

- **Antigravity (`agy`) paths and flags**: `read_file(...)` matches exact paths and recursive absolute dirs (canonicalizing symlinks and `file:///` URIs in `1.5.18+`), never wildcards, and relative filenames match workspace root only. Set `subagent: true` (`mainAgent: false` if subagent-only), `model: flash` (overriding `model: inherit` on `fmind-review-{code,design,security}`), `excludeDefaultComponents: true`, `inheritCustomizations: false`, `inheritMcp: false`, and `commandExecutionPolicy: "off"` for read-only reviewers.
- **Antigravity (`agy`) models and tools**: Frontmatter `model:` (`1.5.25+`) accepts only `inherit`, `flash`, `flash_lite`, `pro` (literal IDs and `effort:` are dropped) and blocks caller `Model=` overrides, while top-level `agy --agent <role>` ignores `model:` and requires `--model`. In `invoke_subagent`, `flash` resolves to `Gemini 4 Hydrogen (High)`, `pro` to `Gemini 4 Hydrogen (XHigh)`, and `inherit` follows the parent model (or `Hydrogen High` under `Orchestrator`). Explicit `tools` replaces `init.tools` defaults (`view_file`, `list_dir`, `find_by_name`, `grep_search`, `finish`, plus `read_url_content`/`search_web` on `_reviewer_web`, since unmapped names can hang). The IDE binds the full read set while the CLI binds `view_file` -> `read_file`, `finish`, `manage_task`, `send_message` (plus `search_web` on `_reviewer_web`). Because `excludeDefaultComponents: true` strips CWD and search tools, always pass absolute paths, pre-captured diffs, bounded file manifests, gate logs, and renders.
- **Copilot (`1.0.120+`)**: Supports `read(path?)`, `write(path?)`, and `shell(...)` `--deny-tool` globs overriding `--allow-all`/`--yolo`, plus `--deny-url`, `--disallow-temp-dir`, and `--sandbox` (MXC). Restrict `tools` to `[read, search]` on both `_reviewer` and `_reviewer_web` (omitting `web`, `execute`, `edit`, `agent`, MCP, since `web` plus `COPILOT_ALLOW_ALL=1` enables local-read plus egress, so Copilot logs live URLs under `UNVERIFIED`).
- **Pi (`1.8.0+`)**: Restricts reviewers to `tools: [read, grep, find, ls]` on both `_reviewer` and `_reviewer_web` (matching Copilot's air-gapped boundary) and keeps built-in `research` air-gapped without `web_fetch`. The optional `subagent` extension runs `pi --mode json -p --no-session --no-approve --exclude-tools subagent --no-mcp` (plus `--tools <list>`, `--no-context-files` when untrusted, and `--append-system-prompt <file>`), defaults to `agentScope: "user"`, requires explicit interactive approval (cached by SHA-256) for project `.pi/agents/` even when `isProjectTrusted()` is true, and defaults project agents without `tools:` to read-only.
- **Shadowing and OS isolation**: Project-local `.agents/agents/`, `.github/agents/`, or `.pi/agents/` shadows globals, so run `dot context --check` and [headless-review](headless-review/GUIDE.md) preflight before reviewing untrusted repos. Pair `--sandbox --settings '{"allowNonWorkspaceAccess":false}'` with `--disable-slash-commands`, and run `fmind-review-factcheck` in `/var/tmp/<sandbox>` with sanitized extracts and loopback `read_url` denies.
