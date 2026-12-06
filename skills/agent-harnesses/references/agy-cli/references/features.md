# Antigravity Feature Choices

Workstation policy for `agy`. Use `agy --help`, `agy changelog`, or [docs index](https://antigravity.google/llms.txt) (`.md`) for reference.

## Modes, Sandboxing & Cost

- **Credits stay opt-in**: `/credits` and `useG1Credits` spend post-quota credits (hidden on business/API-key sessions). Check cost before `/boost`, `/teamwork`, or `/swarm`.
- **`Auto` vs managed `always-proceed`**:
  - New/headless sessions default to `Auto` (`"agentMode": ""` restores `Default`, and `toolPermission: "strict"` overrides `Auto`/`accept-edits`).
  - In `agy 1.5.16+`, `Auto` permits non-workspace reads plus outside-workspace VCS edits and additive-only writes without asking (overwrites outside VCS, hidden/VCS/hook metadata, and `ask`/`deny` still apply). Pass `--sandbox --settings '{"allowNonWorkspaceAccess":false}'` to block non-workspace access.
  - Shell expansion (`$(...)`, backticks, `<(...)`, `{a,b}`) and flags (`git -c ...`) disable prefix matching. Use exact/regex rules.
  - Managed `always-proceed` + `command(*)` in `config.json` override `Auto` and disable OS sandboxing (`read_file(...)` denies never block shell). Isolate untrusted repos in a container/VM.
- **Per-session `--sandbox`**: confines shell commands, blocks `~/.config` and `~/.git-credentials`, and enforces `permissions.deny` at mount level ([sandbox](https://antigravity.google/docs/sandbox/)). `1.5.19+` prints AppArmor/userns sandbox-unavailable reasons in `/config` and `-p --mode auto` fallback warnings. `sandboxProxy.http` pairs `address`+`certFile` and must enforce `read_url`.
- **`--remote-agent`**: runs off-machine (`default`/`accept-edits`/`plan`, exits `2` under `GEMINI_API_KEY`) via `/projects` and OAuth plugins, excluding `-p`, `/codesearch`, `/diff`, `/fork`, `/rewind`, `/btw`, `/voice`, `!`, `@` subagents, and local MCP/plugins/skills. Keep it opt-in only.

## Models, TUI & Voice

- **Models**: prefer **`Orchestrator (Neon)`** (`gemini-pro-orchestrator-neon`, planning on Neon and executing/subagents on Hydrogen) or **`Gemini 4 Neon (Medium)`** with `verbosity: "medium"` for daily work. Reserve `Neon (High)`/`(XHigh)` for hard debugging or architecture. `Gemini 4 Neon` has a 512K context (`Neon`/`Hydrogen` add `xhigh`). Check IDs via `agy models`, one-shot via `/model <model> <prompt>`, effort via `agy -p "/effort"` ([models](https://antigravity.google/docs/models/)).
- **`Orchestrator`**: IDs are `gemini-pro-orchestrator-neon`, `gemini-pro-orchestrator` (Carbon), `gemini-pro-orchestrator-argon`. Pro/Ultra `/model` sets `Planner` (`Neon`/`Carbon`/`Argon`/`Claude Opus 5.5`), `Executor` (`Hydrogen`/`Claude Sonnet 5.5`), and per-role `Effort` (`"orchestrator"`, default `high`, with `/effort` ignored). `1.5.17+` runs single-agent directly when Planner and Executor share model and effort. Enterprise/`AGY_ADC_AUTH` fix Carbon + Hydrogen High.
- **Display, voice & ACP**: `/thinking [on|off]` (`"showThinking"`) streams thoughts. `altScreenMode` `"always"` adds table copy while `"never"` stays inline ([settings & hooks](../GUIDE.md#settings-hooks--permissions)), and `Ctrl+K` approves subagents. `/voice` (`F5`–`F7`) needs personal sessions; over SSH, tunnel `agy mic-serve` (`127.0.0.1:4713`) via `ANTIGRAVITY_MIC` ([voice](https://antigravity.google/docs/cli/commands/voice/)). `agy acp` exposes ACP ([acp](../../../../agent-frameworks/references/acp.md)).

## Multi-Agent, Automation & Budgets

| Mode                                    | Best for                                                                                 | Quota / isolation                                            |
| --------------------------------------- | ---------------------------------------------------------------------------------------- | ------------------------------------------------------------ |
| `invoke_subagent` (`research` / `self`) | 1 to 6 bounded parallel tasks (`Workspace="branch"\|"share"`, depth 10)                  | Pass `Model="flash"` for read-only sweeps to avoid Neon burn |
| `run_workflow`                          | Scripted fan-out over many files/slices or staged pipelines (`ANTIGRAVITY_PYTHON` >=3.8) | High throughput, observable via `Ctrl+T` / `/tasks`          |
| `/swarm`                                | User-only collaborative multi-agent board (`Alt+S`, `@<name>`)                           | Higher quota, best for iterative cross-role authoring        |
| `/teamwork`                             | Multi-agent autonomous delivery on large cross-cutting changes                           | High quota (keep bounded scope)                              |
| `/boost`                                | Deep single-problem reasoning + multi-perspective verification                           | Higher quota (reserve for hard architecture/research)        |
| `/goal`                                 | Long-running unattended loop until exit criteria pass                                    | Bound strictly with tests and time/scope limits              |

- **Browser, schedules & budgets**: `/browser` drives Chrome in CLI ([web-frontend](../../../../web-frontend/SKILL.md)). `/schedule` owns session timers, `~/.gemini/config/sidecars/` owns App sidecars, and [scheduled-jobs](../../../../dot-cli/references/scheduled-jobs/GUIDE.md) owns OS jobs. Bound `/goal`, `/schedule`, and `/learn`. [continuation](../../task-prompts/references/continuation.md) owns `/resume`/`/compact`/`/fork`. Rule budgets are 20k tokens (`defaultRulesBudget`) and 24 KB/file after `@[label](path)` inlines.
