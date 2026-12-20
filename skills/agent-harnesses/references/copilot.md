---
name: copilot
description: "Copilot CLI sessions, non-interactive flags, folder trust, and extensions."
---

# GitHub Copilot CLI

Operate GitHub Copilot CLI sessions safely. [ci-cd](../../github/references/ci-cd/GUIDE.md) owns GitHub Agentic Workflows, and [agent-harnesses](../SKILL.md#workflow) owns the shared harness workflow.

## Host Controls

- **Headless runs**: Pass `-s` to drop banners and chrome, and `--usage-output-file <file>` to record JSON token and credit telemetry even under `-p -s`.
- **Workflows, parallel runs, and ACP**: Use `--fleet` for parallel subagents, `copilot workflow run` for workflows, `copilot sessions import` for session migration, or `copilot --acp` for ACP editors.
- **Scopes and hooks**: Keep CLI, IDE, and cloud agent configs separate. CLI hooks live in `.github/hooks/*.json` and `~/.copilot/hooks/*.json`, so restrict HTTP hooks to loopback or verified HTTPS and vet repo hooks before trusting a folder.
- **Permissions and sandboxing**: `--sandbox` (`/sandbox enable`, `copilot sandbox ca`) runs commands inside OS sandboxes (Seatbelt on macOS 15+, `bwrap` on Linux). `--deny-tool` (`read(.env)`, `write(.env)` globs, `shell(...)`) overrides `--allow-all` and `--yolo`, and can be paired with `--deny-url`, `--disallow-temp-dir`, `--assisted-approval`, `--dynamic-retrieval`, or `--disable-builtin-mcps`.
- **Keep secrets out of argv and output**: Pass secret names via `--secret-env-vars=KEY1,KEY2` to strip them from shell and MCP envs and mask them in `--output-format json` (any value echoed into a tool result still enters model context and history).
- **Separate tool approval from folder trust**: `--allow-all-tools` and `COPILOT_ALLOW_ALL=1` approve tools only, while `COPILOT_ALLOW_ALL=true` also trusts cwd and loads repo skills, hooks, and MCPs. Prefer `--trust-folder` per reviewed run, and require approval before `--share-gist`.
- **Settings and shell env**: Config lives in `~/.copilot/settings.json` (`configs/copilot-settings.json` in `fmind/dot` manages safety, privacy, `autopilot`/`allow-all`, `vim`, `effortLevel: "high"`, `theme: "default"`, `commandHistoryMaxSize: 500`, `footer`, `notifications`, and `terminalNotifications`) and `~/.copilot/config.json` (`"trustedFolders"` via `dot trust`). Set `COPILOT_DISABLE_LOGIN_SHELL_ENV=1` so mise shims survive shell startup, pass `--disable-client-telemetry` on GitHub App installation token runs, and disable desktop notifications inside Zellij where `OSC 7501` owns alerts.

```bash
copilot -p "<task>" -s --output-format json --usage-output-file usage.json
```

## Official Skills

- [CLI skills docs](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-skills)
- [Awesome Copilot](https://github.com/github/awesome-copilot) (community-contributed, not first-party, so vet before enabling)

## Documentation

- [Copilot CLI documentation](https://docs.github.com/en/copilot/how-tos/copilot-cli)
- [Command reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference)
- [Copilot CLI releases](https://github.com/github/copilot-cli/releases)
