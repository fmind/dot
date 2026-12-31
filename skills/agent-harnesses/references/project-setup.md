---
name: project-setup
description: "Set up repo AGENTS.md, shared skills, host discovery, and overrides."
---

# Set Up Agents on a Project

Author shared project instructions and skills once, adding host overrides only where needed ([AGENTS.md](https://agents.md), [Agent Skills](https://agentskills.io/specification)).

[docs/repository](../../docs/references/repository.md) owns instruction prose, and [mcp-setup](mcp-setup.md) owns MCP registration.

## Workflow

### 1. Inspect existing setup first

- Preserve existing `AGENTS.md`, host configs, skills, and user settings before making changes.

### 2. Create the shared layer

- Seed `AGENTS.md` from [AGENTS.md.template](../templates/AGENTS.md.template) when creating a new repository (`.template` prevents auto-loading).
- Add `.agents/skills/<name>/SKILL.md` only when a second recurring repo workflow earns a skill.
- Create gitignored `.agents/prompts/` on demand for handoffs per [task-prompts](task-prompts.md).
- Antigravity, Copilot, Pi, Cursor, and other `AGENTS.md` hosts read `.agents/` natively.

### 3. Keep unused host state globally ignored and add overrides on demand

- Keep `.claude/`, `.gemini/`, and `.pi/` in global `~/.config/git/ignore` (not repo `.gitignore`), avoiding `.claude/skills` symlinks and `CLAUDE.md` files.
- Keep machine- or workspace-local context in `~/.agents/LOCAL.md`, `.agents/LOCAL.md`, and `.agents/skills/local-*` (all globally gitignored).
- Add `.github/copilot-instructions.md` only for Copilot additions and preserve third-party host files on external repos.
- Add static read-only reviewer roles only when [subagent](../../subagent/SKILL.md) justifies them.

### 4. Verify discovery and vet vendor skills

- Launch each CLI at the repo root, run `dot context --check`, and confirm instructions, skills, and MCP via the discovery table below.
- Listings prove discovery only, captured model inputs prove prompt inclusion, and instrumented tests prove behavioral compliance.
- Vet third-party packages via [vendor-skills](vendor-skills.md), and sync doc and skill updates through [docs/repository](../../docs/references/repository.md).

## Host discovery

Where managed hosts load the persona, global skills (`~/.agents/skills`), and workspace skills, plus their read-only check:

| Host        | Persona                                                      | Global skills                                                          | Workspace skills                                         | Read-only listing                                      |
| ----------- | ------------------------------------------------------------ | ---------------------------------------------------------------------- | -------------------------------------------------------- | ------------------------------------------------------ |
| Antigravity | `~/.gemini/{AGENTS,GEMINI}.md` (or `~/.gemini/config/`)      | `~/.agents/skills` and `~/.gemini/config/skills` -> `~/.agents/skills` | `.agents/skills` (walks up to repo root)                 | `/skills` in-session (`/skills reload` refreshes)      |
| Copilot     | `~/.copilot/copilot-instructions.md`                         | `~/.copilot/skills` or `~/.agents/skills`                              | `.github/skills`, `.agents/skills`, or `.claude/skills`  | `copilot skill list --json`, `instruction list --json` |
| Pi          | `~/.pi/agent/AGENTS.md` (symlinked to `~/.agents/AGENTS.md`) | `~/.agents/skills` (native) or `~/.pi/agent/skills`                    | `.agents/skills` (walks up to repo root) or `.pi/skills` | `/skill:` autocomplete, `pi list`                      |

### Same-name resolution

Observed precedence when skills or commands collide:

| Host        | Global vs project skill                              | Built-in command vs skill                          |
| ----------- | ---------------------------------------------------- | -------------------------------------------------- |
| Antigravity | Project overrides global                             | Built-ins can shadow skills                        |
| Copilot     | Project > `--plugin-dir` > personal, silently        | Built-in keeps `/name`, skill loses slash shortcut |
| Pi          | Project (`.agents/skills` / `.pi/skills`) > personal | Skills use `/skill:<name>`, built-ins keep `/name` |

Keep skill names unique across global and project scopes and host built-ins.

`dot context --check` flags duplicates between `~/.agents/skills` and `.agents/skills`, while `gh skill list` scans disk without proving runtime loading.

## Gotchas

- **One rule body**: Never create project `CLAUDE.md` or `CLAUDE.local.md`, because Claude Code loads either instead of `AGENTS.md`.
- **Vet repo configs before enabling**: Review repository hooks, MCP servers, skills, plugins, and custom agents first.
- **Keep client skills project-local**: Store org or client skills, plugins, agents, and rules in repo `.agents/` on multi-tenant machines.
- **No client packages in global dirs**: Never place client packages in global `~/.gemini/config/{skills,plugins,agents}` or `~/.agents/`.
