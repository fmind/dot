# Antigravity Feature Choices

Workstation policy for `agy`. Use `agy --help`, `agy changelog`, or [docs index](https://antigravity.google/llms.txt) (`.md`) for reference.

## Modes, Sandboxing & Cost

- **Credits stay opt-in**: `/credits` and `useG1Credits` spend post-quota credits (hidden on business/API-key sessions). Check cost before `/boost`, `/teamwork`, or `/swarm`.
- **`Auto` vs managed `always-proceed`**:
  - New/headless sessions default to `Auto` (`"agentMode": ""` restores `Default`, and `toolPermission: "strict"` overrides `Auto`/`accept-edits`).
  - In `agy 1.5.16+`, `Auto` permits non-workspace reads plus outside-workspace VCS edits and additive-only writes without asking (overwrites outside VCS, hidden/VCS/hook metadata, and `ask`/`deny` still apply); `1.6.0+` also auto-approves MCP tools with `readOnlyHint: true` (unless `destructiveHint: true`). Pass `--sandbox --settings '{"allowNonWorkspaceAccess":false}'` to block non-workspace access.
  - Shell expansion (`$(...)`, backticks, `<(...)`, `{a,b}`) and flags (`git -c ...`) disable prefix matching. Use exact/regex rules.
  - Managed `always-proceed` and the Remote Control `TURBO` preset in `config.json` override `Auto` and disable OS sandboxing (`read_file(...)` denies never block shell). Isolate untrusted repos in a container/VM.
- **Per-session `--sandbox`**:
  - Confines shell commands, blocks `~/.config` and `~/.git-credentials`, and enforces `permissions.deny` at mount level ([sandbox](https://antigravity.google/docs/sandbox/)).
  - `1.5.19+` prints AppArmor/userns sandbox-unavailable reasons in `/config` and `-p --mode auto` fallback warnings; `sandboxProxy.http` pairs `address`+`certFile` and must enforce `read_url`.
- **`--remote-agent`**: runs off-machine (`default`/`accept-edits`/`plan`, exits `2` under `GEMINI_API_KEY`) via `/projects` and OAuth plugins (`/credentials`, `/plugin`), excluding `-p`, `/diff`, `/fork`, `/rewind`, `/btw`, `/voice`, `!`, `@` subagents, and local MCP/plugins/skills. Keep it opt-in only.

## Models, TUI & Voice

- **Models**:
  - Prefer **`Gemini Helium (High)`** (`gemini-helium`) or **`Orchestrator (Neon)`** (`gemini-pro-orchestrator-neon` with `Neon (High)` planner and `Helium (High)` executor) daily, reserving `Neon (High)`/`(XHigh)` for hard debugging or architecture.
  - `Gemini 4 Neon` carries a 512K context (`Neon`/`Helium`/`Hydrogen` add `xhigh`); `1.5.31+` honors each model family's server default effort on switch, and check IDs via `agy models` and `/model <model> <prompt>` ([models](https://antigravity.google/docs/models/)).
- **`Orchestrator`**:
  - IDs are `gemini-pro-orchestrator-neon` and `gemini-pro-orchestrator` (Carbon).
  - `/model` sets `Planner` (`Neon`/`Carbon`/`Claude Opus 5.5`), `Executor` (`Helium`/`Neon`/`Hydrogen`/`Claude Sonnet 5.5`), and per-role `Effort`.
  - `1.5.28+` resolves eligible roles dynamically on Enterprise/Vertex/`AGY_ADC_AUTH` too, and `1.5.30+` fetches live catalogs under `AGY_ADC_AUTH`.
- **Display & subagent UI**: `/thinking [on|off]` (`"showThinking"`) streams thoughts, `altScreenMode` controls alternate-screen copy vs inline output, and `Ctrl+K` approves subagents.
- **Voice & ACP**: `/voice` (`F5`-`F7`) needs personal sessions (tunnel `agy mic-serve` on `127.0.0.1:4713` via `ANTIGRAVITY_MIC` over SSH; [voice](https://antigravity.google/docs/cli/commands/voice/)), and `agy acp` exposes ACP ([acp](../../../../agent-frameworks/references/acp.md)).

## Multi-Agent, Automation & Budgets

| Mode                                    | Best for                                                                                                        | Quota / isolation                                            |
| --------------------------------------- | --------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------ |
| `invoke_subagent` (`research` / `self`) | 1 to 6 bounded parallel tasks (`Workspace="branch"\|"share"`, depth 10, non-interactive by default in `1.6.0+`) | Pass `Model="flash"` for read-only sweeps to avoid Neon burn |
| `run_workflow`                          | Scripted fan-out over many files/slices or staged pipelines (`ANTIGRAVITY_PYTHON` >=3.8)                        | High throughput, observable via `Ctrl+T` / `/tasks`          |
| `/swarm`                                | User-only collaborative multi-agent board (`Alt+S`, `@<name>`)                                                  | Higher quota, best for iterative cross-role authoring        |
| `/teamwork`                             | Multi-agent autonomous delivery on large cross-cutting changes                                                  | High quota (keep bounded scope)                              |
| `/boost`                                | Deep single-problem reasoning + multi-perspective verification                                                  | Higher quota (reserve for hard architecture/research)        |
| `/goal`                                 | Long-running unattended loop until exit criteria pass                                                           | Bound strictly with tests and time/scope limits              |

- **Browser, schedules & continuation**: `/browser` drives Chrome in CLI ([web-frontend](../../../../web-frontend/SKILL.md)), `/schedule` owns session timers, `~/.gemini/config/sidecars/` owns App sidecars, [scheduled-jobs](../../../../dot-cli/references/scheduled-jobs/GUIDE.md) owns OS jobs, and [continuation](../../task-prompts/references/continuation.md) owns `/resume`/`/compact`/`/fork`.
- **Rule budgets**: bound `/goal`, `/schedule`, and `/learn`; rule budgets cap at 20k tokens (`defaultRulesBudget`) and 24 KB/file after `@[label](path)` inlines.
