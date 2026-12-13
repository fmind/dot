---
name: project-setup
description: "Set up repo AGENTS.md, shared skills, discovery, host overrides, and vendor skills."
---

# Set Up Agents on a Project

Author shared project instructions and skills once, adding host overrides only where needed. [docs/repository](../../docs/references/repository/GUIDE.md) owns instruction prose, and [mcp-setup](mcp-setup.md) owns MCP registration.

## Workflow

### 1. Inspect existing setup first

- Preserve existing `AGENTS.md`, host configs, skills, and user settings before making changes.

### 2. Create the shared layer

- Seed `AGENTS.md` from [AGENTS.md.template](../templates/AGENTS.md.template) when no stack template supplied one (`.template` prevents auto-loading).
- Add `.agents/skills/<name>/SKILL.md` only when a second recurring repo workflow earns a skill (`mkdir -p .agents/skills`), and create gitignored `.agents/prompts/` on demand for handoffs ([task-prompts](task-prompts/GUIDE.md)). Antigravity, Copilot, Pi, Cursor, and other [AGENTS.md](https://agents.md) hosts read `.agents/` natively.

### 3. Keep unused host state ignored and add overrides on demand

- Keep `.claude/`, `.gemini/`, and `.pi/` in `.gitignore` without `.claude/skills` symlinks or `CLAUDE.md` files.
- Add host-only files only when required: `.github/copilot-instructions.md` for Copilot additions, existing third-party host files on external repos, or native custom-agent roles when [cross-harness-agents](cross-harness-agents.md) justifies them (Antigravity honors `.gitignore`).

### 4. Verify discovery and vet vendor skills

- Launch each CLI at the repo root, run `dot context --check`, and confirm instructions, skills, and MCP via [host-discovery.md](host-discovery.md) (listing proves discovery, not compliance).
- Vet third-party packages via [vendor-skills.md](vendor-skills.md) (`skills find`/`add`/`install` vs preview `gh skill`), and sync doc and skill updates through [docs/repository](../../docs/references/repository/GUIDE.md).

```bash
dot context --check
```

## Gotchas

- **One rule body**: Never create project `CLAUDE.md` or `CLAUDE.local.md`, because Claude Code loads either instead of `AGENTS.md`.
- **Vet repo configs before enabling**: Review repository hooks, MCP servers, skills, plugins, and custom agents first.
- **Keep client skills and plugins project-local on multi-tenant machines**: Store org or client skills, plugins, agents, and rules in repo `.agents/` rather than global `~/.gemini/config/{skills,plugins,agents,rules}.json` so they never bleed into unrelated sessions.
- **Support mixed-audience teams**: For shared starter templates serving both non-technical teammates and engineers, include an explicit `Interaction Mode: Discovery | Expert` setting in `AGENTS.md` (guided explanations and confirmation prompts vs terse execution).

## Documentation

- [AGENTS.md standard](https://agents.md)
- [Agent Skills specification](https://agentskills.io/specification)
- [vercel-labs/skills](https://github.com/vercel-labs/skills)
- [fmind/agent-supagents](https://github.com/fmind/agent-supagents)
- Companion skills: [cross-harness-agents](cross-harness-agents.md), [docs/repository](../../docs/references/repository/GUIDE.md), [skillify](../../skillify/SKILL.md), [subagent](../../subagent/SKILL.md).
