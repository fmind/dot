# Antigravity Feature Choices

Workstation policy for `agy`.

Check live behavior via `agy --help`, `agy changelog`, or [docs index](https://antigravity.google/llms.txt).

## Modes, Sandboxing & Cost

### Credits and modes

- **Credits opt-in**: `/credits` and `useG1Credits` spend post-quota credits (hidden on business or API-key sessions).
- **Check cost**: Confirm quota impact before `/boost`, `/teamwork`, or `/swarm`.
- **Mode defaults**: Sessions default to `Auto`, `"agentMode": ""` restores `Default`, and `toolPermission: "strict"` overrides `Auto` and `accept-edits`.
- **`Auto` scope**: Permits non-workspace reads, outside-workspace VCS edits, additive writes, and read-only non-destructive MCP tools while enforcing metadata, overwrite, and `ask` or `deny` rules.
- **Prefix bypasses**: Shell expansions like `$(...)`, backticks, `<(...)`, `{a,b}`, or `git -c` disable prefix matching, so use exact or regex rules.
- **Managed `always-proceed`**: Overrides `Auto` alongside Remote Control `TURBO` and disables OS sandboxing, so isolate untrusted repos in a container or VM.

### Sandboxing and remote agents

- **`--sandbox`**: Confines shell commands, blocks `~/.config` and `~/.git-credentials`, and enforces `permissions.deny` at mount level per [sandbox](https://antigravity.google/docs/sandbox/).
- **Diagnostics**: `/config` reports AppArmor or userns gaps, `-p --mode auto` warns on fallback, and `sandboxProxy.http` pairs `address` and `certFile` while enforcing `read_url`.
- **`--remote-agent`**: Runs off-machine using `/projects` and OAuth plugins (`default`, `accept-edits`, `plan`) and exits `2` under `GEMINI_API_KEY`.
- **Exclusions**: Drops `-p`, `/diff`, `/fork`, `/rewind`, `/btw`, `/voice`, `!`, `@` subagents, and local MCP, plugins, or skills, so keep it opt-in.

```bash
# Block non-workspace access inside a sandboxed run:
agy --sandbox --settings '{"allowNonWorkspaceAccess":false}'
```

## Models, TUI & Voice

### Model selection

- **Daily**: Check `agy models` and prefer the current efficiency-default model or Orchestrator mode for routine work.
- **Hard tasks**: Step up to a higher-reasoning tier and `xhigh` effort only for difficult debugging or architecture.
- **Context**: Verify context windows and supported effort levels in `agy models`, noting switching honors server default effort.

```bash
agy models
```

### Orchestrator

- **IDs**: Inspect `agy models` for the current Orchestrator model IDs.
- **Roles**: `/model` sets `Planner`, `Executor`, and `Effort` dynamically across personal, Enterprise, Vertex, and `AGY_ADC_AUTH` catalogs.

### Display, voice, and ACP

- **Display**: `/thinking [on|off]` toggles `showThinking`, `altScreenMode` switches copy mode, and `Ctrl+K` approves subagents.
- **Voice**: `/voice` (`F5`-`F7`) requires personal sessions, tunneling `agy mic-serve` on `127.0.0.1:4713` via `ANTIGRAVITY_MIC` over SSH per [voice](https://antigravity.google/docs/cli/commands/voice/).
- **ACP**: `agy acp` exposes ACP per [acp](../../../../agent-frameworks/references/acp.md).

## Multi-Agent, Automation & Budgets

### Multi-agent modes

| Mode              | Best for                                              | Quota or isolation                        |
| ----------------- | ----------------------------------------------------- | ----------------------------------------- |
| `invoke_subagent` | 1 to 6 parallel tasks (`branch` or `share`, depth 10) | Pass `Model="flash"` for read-only sweeps |
| `run_workflow`    | Scripted fan-out (`ANTIGRAVITY_PYTHON` `>=3.8`)       | High throughput, `Ctrl+T` or `/tasks`     |
| `/swarm`          | User-only board (`Alt+S`, `@<name>`)                  | Higher quota, iterative authoring         |
| `/teamwork`       | Autonomous cross-cutting changes                      | High quota, keep bounded                  |
| `/boost`          | Deep reasoning and verification                       | Higher quota, hard problems               |
| `/goal`           | Unattended loop until exit passes                     | Bound strictly with tests and scope       |

### Automation routing and rule budgets

| Need                           | Owner                                                                    |
| ------------------------------ | ------------------------------------------------------------------------ |
| Chrome automation              | `/browser` ([web-frontend](../../../../web-frontend/SKILL.md))           |
| Session timers                 | `/schedule`                                                              |
| App sidecars                   | `~/.gemini/config/sidecars/`                                             |
| OS jobs                        | [scheduled-jobs](../../../../dot-cli/references/scheduled-jobs/GUIDE.md) |
| `/resume`, `/compact`, `/fork` | [continuation](../../task-prompts/references/continuation.md)            |

- **Bound loops**: Set explicit limits on `/goal`, `/schedule`, and `/learn`.
- **Rule budgets**: Cap at 20k tokens (`defaultRulesBudget`) and 24 KB per file after `@[label](path)` inlines.
