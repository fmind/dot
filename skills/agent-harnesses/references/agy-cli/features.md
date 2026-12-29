# Antigravity Feature Choices

Workstation policy for `agy`. Check live behavior via `agy --help`, `agy changelog`, or [docs index](https://antigravity.google/llms.txt).

## Modes, Sandboxing & Cost

- **Credits and modes**: `/credits` and `useG1Credits` are opt-in (check quota before `/boost`, `/teamwork`, `/swarm`).
- Default is `Auto` (`"agentMode": ""` restores `Default`, and `toolPermission: "strict"` overrides `Auto`/`accept-edits`).
- **Prefix bypasses and `always-proceed`**: Shell expansions (`$(...)`, backticks, `<(...)`, `{a,b}`, `git -c`) bypass prefix matching.
- Seeded `toolPermission: "always-proceed"` and Remote Control `TURBO` override `Auto` and disable OS sandboxing.
- **Secret-path deny floor**: Managed `deny` lists in `antigravity-settings.json` and `antigravity-remote.json` focus strictly on secret and credential paths (human-only read/edit, `sudo` allowed).
- **Desktop App toggles**: Enable _Prevent sleep_, _Keep in menu bar_, _Software Engineering_ layout, _Send Immediately_, and _Context and quota indicator_.
- **Desktop Workspace Trust**: Trust parent roots like `~/fmind` in _Settings > Projects_ (never `$HOME`) so repo hooks and MCP servers load.
- **`--sandbox`**: Confines shell commands, blocks `~/.config` and `~/.git-credentials`, and enforces `permissions.deny` at mount level ([sandbox](https://antigravity.google/docs/sandbox/)).
- `/config` flags AppArmor/userns gaps, and `sandboxProxy.http` enforces `read_url`.
- **`--remote-agent`**: Runs off-machine using `/projects` and OAuth plugins (exits `2` under `GEMINI_API_KEY`). Drops `-p`, `/diff`, `/fork`, `/rewind`, `/btw`, `/voice`, `!`, `@`, and local MCP, plugins, or skills.

```bash
agy --sandbox --settings '{"allowNonWorkspaceAccess":false}'
```

## Models, Display, Voice & ACP

- **Models**: Run `agy models` and use the efficiency default or Orchestrator (`/model` sets Planner, Executor, Effort). Step up to higher reasoning and `xhigh` only for hard architecture or debugging.
- **Display, voice, ACP**: `/thinking [on|off]` toggles `showThinking`, `altScreenMode` switches copy mode, and `Ctrl+K` approves subagents.
- `/voice` tunnels `agy mic-serve` on `127.0.0.1:4713` via `ANTIGRAVITY_MIC` ([voice](https://antigravity.google/docs/cli/commands/voice/)).
- `agy acp` exposes the [Agent Client Protocol](https://agentclientprotocol.com/) for editor-agent sessions.

## Multi-Agent, Automation & Budgets

| Mode              | Best for                                              | Quota or isolation                        |
| ----------------- | ----------------------------------------------------- | ----------------------------------------- |
| `invoke_subagent` | 1 to 6 parallel tasks (`branch` or `share`, depth 10) | Pass `Model="flash"` for read-only sweeps |
| `run_workflow`    | Scripted fan-out (`ANTIGRAVITY_PYTHON` `>=3.8`)       | High throughput, `Ctrl+T` or `/tasks`     |
| `/swarm`          | User-only board (`Alt+S`, `@<name>`)                  | Higher quota, iterative authoring         |
| `/teamwork`       | Autonomous cross-cutting changes                      | High quota, keep bounded                  |
| `/boost`          | Deep reasoning and verification                       | Higher quota, hard problems               |
| `/goal`           | Unattended loop until exit passes                     | Bound strictly with tests and scope       |

| Need                           | Owner                                                                 |
| ------------------------------ | --------------------------------------------------------------------- |
| Chrome automation              | `/browser` ([web-frontend](../../../web-frontend/SKILL.md))           |
| Session timers / sidecars      | `/schedule` / `~/.gemini/config/sidecars/`                            |
| OS jobs                        | [scheduled-jobs](../../../dot-cli/references/scheduled-jobs/GUIDE.md) |
| `/resume`, `/compact`, `/fork` | [continuation](../task-prompts/continuation.md)                       |

- **Bound loops and rule budgets**: Cap `/goal`, `/schedule`, and `/learn` explicitly. Keep rules under 20k tokens (`defaultRulesBudget`) and 24 KB per file after `@[label](path)` inlines.
