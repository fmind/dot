---
name: agent-harnesses
description: "Configure Antigravity (agy, Remote Control, SDK), Copilot, Pi, MCP: settings, AGENTS.md, extensions, sessions."
---

# Agent Harnesses & Project Setup

Operate Antigravity (`agy`), Copilot, and Pi (`pi`), register MCP servers, and configure shared repository `AGENTS.md`, `.agents/skills/`, host overrides, and vendor skills without mixing settings or lifecycles.

## Workflow

- **Check version docs before calling features missing**: CLI `--help` can omit newer flags or options.
- **Verify precedence and permissions**: Hooks, repo configs, and extensions run code, so vet them before enabling.
- **Verify discovery**: Confirm live context budgets and host listings via [project-setup](references/project-setup.md) and [host-discovery](references/host-discovery.md).

```bash
dot context --check
```

## Task guides

<!-- guides:start -->

- [agy-cli](references/agy-cli/GUIDE.md): Operate agy CLI sessions, managed settings, auth, hooks, and custom agents.
- [antigravity-sdk](references/antigravity-sdk/GUIDE.md): Python SDK orchestration, policy, subagents, and lifecycle.
- [copilot](references/copilot.md): Copilot CLI sessions, non-interactive flags, folder trust, and extensions.
- [cross-harness-agents](references/cross-harness-agents.md): Decide when a custom agent role pays off, write per-host definitions, and verify discovery.
- [headless-review](references/headless-review/GUIDE.md): Structured headless agy review with JSON schema and fail-closed exit checks.
- [mcp-setup](references/mcp-setup.md): Add, vet, or fix MCP servers across coding hosts and verify live access.
- [notifications](references/notifications.md): Zellij OSC 7501 turn attention, push alerts, brain context hooks.
- [pi](references/pi.md): Operate Pi CLI fallback sessions, lean managed settings, and local models.
- [project-setup](references/project-setup.md): Set up repo AGENTS.md, shared skills, discovery, host overrides, and vendor skills.
- [remote-control](references/remote-control.md): Headless agy Remote Control: session tunnels, daemon, and project registry.
- [statusline](references/statusline.md): Configure or diagnose the managed agy status line and terminal title.
- [task-prompts](references/task-prompts/GUIDE.md): Write task, delegation, and handoff prompts, or resume, compact, and fork agy sessions.

<!-- guides:end -->

## Gotchas

- **Edit managed keys in `fmind/dot`**: `configs/*.json` specs merge Antigravity, Copilot, and Pi settings via `dot sync` (`run_after_dot-sync.sh`). Direct edits revert on `chezmoi apply --force`, so edit the source, preview via `mise run diff`, and apply.

## Documentation

- [Antigravity CLI](https://antigravity.google/docs/cli/reference/)
- [Python SDK](https://antigravity.google/docs/sdk/overview/)
- [Remote Control](https://antigravity.google/docs/remote-control/)
- [MCP](https://modelcontextprotocol.io/docs/getting-started/intro)
- [AGENTS.md](https://agents.md)
- Companion skills: [subagent](../subagent/SKILL.md), [skillify](../skillify/SKILL.md), [docs](../docs/SKILL.md), [dot-cli](../dot-cli/SKILL.md).
