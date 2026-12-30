---
name: agent-harnesses
description: "Configure Antigravity (agy), Copilot, Pi, MCP: settings, AGENTS.md, skills, sessions."
---

# Agent Harnesses & Project Setup

Operate Antigravity (`agy`), Copilot, and Pi (`pi`), register MCP servers, and configure shared repo `AGENTS.md`, skills, and host overrides cleanly.

## Workflow

### Verify docs, permissions, and discovery

- **Check live host docs first**: Built-in `antigravity-guide` and `agy-customizations` skills own Antigravity internals, and CLI `--help` can lag newer flags.
- **Verify precedence and permissions**: Hooks, repo configs, MCP servers, and extensions run code, so vet them before enabling.
- **Verify discovery**: Confirm live context budgets and host listings via [project-setup](references/project-setup.md).

```bash
dot context --check
```

## Task guides

<!-- guides:start -->

- [antigravity](references/antigravity.md): Workstation Antigravity (agy) managed settings, shared server, permissions, and maintenance.
- [fallback-harnesses](references/fallback-harnesses.md): Workstation Copilot and Pi fallback deltas, managed settings, and sandboxing.
- [mcp-setup](references/mcp-setup.md): Add, vet, or fix MCP servers across coding hosts and verify live access.
- [project-setup](references/project-setup.md): Set up repo AGENTS.md, shared skills, host discovery, and overrides.
- [task-prompts](references/task-prompts.md): Write task, delegation, and handoff prompts, or resume and fork sessions.
- [vendor-skills](references/vendor-skills.md): Search, pin, vet, and install third-party skill bundles without global installs.

<!-- guides:end -->

## Gotchas

- **Edit managed keys in `fmind/dot`**: `configs/*.json` specs merge Antigravity, Copilot, and Pi settings via `dot sync` (`run_after_dot-sync.sh`).
- **Avoid direct target edits**: Direct edits revert on `chezmoi apply --force`, so edit the source, preview via `mise run diff`, and apply.

## Documentation

- [subagent](../subagent/SKILL.md)
