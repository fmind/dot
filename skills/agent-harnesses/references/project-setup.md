---
name: project-setup
description: "Set up repo AGENTS.md, shared skills, discovery, host overrides, and vendor skills."
---

# Set Up Agents on a Project

Author shared project instructions and skills once, adding host overrides only where needed.

[docs/repository](../../docs/references/repository/GUIDE.md) owns instruction prose, and [mcp-setup](mcp-setup.md) owns MCP registration.

## Workflow

### 1. Inspect existing setup first

- Preserve existing `AGENTS.md`, host configs, skills, and user settings before making changes.

### 2. Create the shared layer

- Seed `AGENTS.md` from [AGENTS.md.template](../templates/AGENTS.md.template) when no stack template supplied one (`.template` prevents auto-loading).
- Add `.agents/skills/<name>/SKILL.md` only when a second recurring repo workflow earns a skill.
- Create gitignored `.agents/prompts/` on demand for handoffs per [task-prompts](task-prompts/GUIDE.md).
- Antigravity, Copilot, Pi, Cursor, and other [AGENTS.md](https://agents.md) hosts read `.agents/` natively.

```bash
mkdir -p .agents/skills
```

### 3. Keep unused host state globally ignored and add overrides on demand

- Keep `.claude/`, `.gemini/`, and `.pi/` in global `~/.config/git/ignore` (not repo `.gitignore`), avoiding `.claude/skills` symlinks and `CLAUDE.md` files.
- Add `.github/copilot-instructions.md` only for Copilot additions, preserve existing third-party host files on external repos, and add native custom-agent roles only when [cross-harness-agents](cross-harness-agents.md) justifies them.

### 4. Verify discovery and vet vendor skills

- Launch each CLI at the repo root, run `dot context --check`, and confirm instructions, skills, and MCP via [host-discovery.md](host-discovery.md).
- Remember that listings prove discovery only, not behavioral compliance.
- Vet third-party packages via [vendor-skills.md](vendor-skills.md), and sync doc and skill updates through [docs/repository](../../docs/references/repository/GUIDE.md).

```bash
dot context --check
```

## Gotchas

- **One rule body**: Never create project `CLAUDE.md` or `CLAUDE.local.md`, because Claude Code loads either instead of `AGENTS.md`.
- **Vet repo configs before enabling**: Review repository hooks, MCP servers, skills, plugins, and custom agents first.
- **Keep client skills project-local**: On multi-tenant machines, store org or client skills, plugins, agents, and rules in repo `.agents/` rather than global `~/.gemini/config/{skills,plugins,agents}` or `~/.agents/`.
- **Support mixed-audience teams**: Include an explicit `Interaction Mode: Discovery | Expert` setting in shared starter `AGENTS.md` templates serving both non-technical teammates and engineers.

## Documentation

- [AGENTS.md standard](https://agents.md)
- [Agent Skills specification](https://agentskills.io/specification)
- [vercel-labs/skills](https://github.com/vercel-labs/skills)
- [fmind/supagents](https://github.com/fmind/supagents)
- [cross-harness-agents](cross-harness-agents.md)
- [docs/repository](../../docs/references/repository/GUIDE.md)
- [skillify](../../skillify/SKILL.md)
- [subagent](../../subagent/SKILL.md)
