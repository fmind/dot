---
name: project-setup
description: "Set up repo AGENTS.md, shared skills, discovery, host overrides, and vendor skills."
---

# Set Up Agents on a Project

Author shared project instructions and skills once, adding host overrides only where needed ([AGENTS.md](https://agents.md), [Agent Skills](https://agentskills.io/specification)).

[docs/repository](../../docs/references/repository/GUIDE.md) owns instruction prose, and [mcp-setup](mcp-setup.md) owns MCP registration.

## Workflow

### 1. Inspect existing setup first

- Preserve existing `AGENTS.md`, host configs, skills, and user settings before making changes.

### 2. Create the shared layer

- Seed `AGENTS.md` from [AGENTS.md.template](../templates/AGENTS.md.template) when no stack template supplied one (`.template` prevents auto-loading).
- Add `.agents/skills/<name>/SKILL.md` only when a second recurring repo workflow earns a skill.
- Create gitignored `.agents/prompts/` on demand for handoffs per [task-prompts](task-prompts.md).
- Antigravity, Copilot, Pi, Cursor, and other `AGENTS.md` hosts read `.agents/` natively.

### 3. Keep unused host state globally ignored and add overrides on demand

- Keep `.claude/`, `.gemini/`, and `.pi/` in global `~/.config/git/ignore` (not repo `.gitignore`), avoiding `.claude/skills` symlinks and `CLAUDE.md` files.
- Add `.github/copilot-instructions.md` only for Copilot additions and preserve third-party host files on external repos.
- Add native custom-agent roles only when [cross-harness-agents](cross-harness-agents.md) justifies them.

### 4. Verify discovery and vet vendor skills

- Launch each CLI at the repo root, run `dot context --check`, and confirm instructions, skills, and MCP via [host-discovery.md](host-discovery.md).
- Listings prove discovery only, not behavioral compliance.
- Vet third-party packages via [vendor-skills.md](vendor-skills.md), and sync doc and skill updates through [docs/repository](../../docs/references/repository/GUIDE.md).

## Gotchas

- **One rule body**: Never create project `CLAUDE.md` or `CLAUDE.local.md`, because Claude Code loads either instead of `AGENTS.md`.
- **Vet repo configs before enabling**: Review repository hooks, MCP servers, skills, plugins, and custom agents first.
- **Keep client skills project-local**: Store org or client skills, plugins, agents, and rules in repo `.agents/` on multi-tenant machines.
- Never place client packages in global `~/.gemini/config/{skills,plugins,agents}` or `~/.agents/`.
- **Support mixed-audience teams**: Set `Interaction Mode: Discovery | Expert` in shared starter `AGENTS.md` templates serving both non-technical teammates and engineers.
