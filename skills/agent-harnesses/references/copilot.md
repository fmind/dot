---
name: copilot
description: "Copilot CLI sessions, non-interactive flags, folder trust, and extensions."
---

# GitHub Copilot CLI

Operate GitHub Copilot CLI sessions safely.

[ci-cd](../../github/references/ci-cd/GUIDE.md) owns GitHub Agentic Workflows, and [agent-harnesses](../SKILL.md#workflow) owns the shared harness workflow.

## Host Controls

### Sessions and headless flags

- **Headless runs**: Pass `-s` to drop banners and `--usage-output-file <file>` to record JSON token telemetry even under `-p -s`.
- **Parallel and ACP runs**: Use `--fleet` for parallel subagents and `--acp` for ACP editors.
- **Workflows and sessions**: Run workflows and import sessions with the subcommands below.

```bash
copilot -p "<task>" -s --output-format json --usage-output-file usage.json
# Workflows and session migration:
copilot workflow run <workflow>
copilot sessions import <path>
```

### Permissions and sandboxing

- **Sandboxing**: `--sandbox` runs commands in Seatbelt on macOS 15+ or `bwrap` on Linux, managed via `/sandbox enable` and `copilot sandbox ca`.
- **Deny rules**: `--deny-tool` globs (`read(.env)`, `write(.env)`, `shell(...)`) override `--allow-all` and `--yolo`.
- **Hardening flags**: Pair denies with `--deny-url`, `--disallow-temp-dir`, `--assisted-approval`, `--dynamic-retrieval`, or `--disable-builtin-mcps`.
- **Secrets handling**: `--secret-env-vars=KEY1,KEY2` strips secrets from child envs and JSON output, though echoed values still enter context.

### Trust, hooks, and interactive defaults

- **Scopes and hooks**: Separate CLI, IDE, and cloud configs, keep HTTP hooks on loopback or verified HTTPS, and vet repo hooks before trust.
- **Tool approval vs trust**: `--allow-all-tools` and `COPILOT_ALLOW_ALL=1` approve tools only, while `COPILOT_ALLOW_ALL=true` also trusts cwd.
- **Autopilot modal**: `defaultPermissionMode: "allow-all"` and `defaultMode: "autopilot"` skip the modal only when org `permissions.defaultMode` allows it.
- **Fish wrapper**: The Fish `copilot` wrapper delegates to `dot-harness copilot` without injecting flags, relying on `configs/copilot-settings.json` defaults and explicit CLI flags.
- **Explicit consent**: Prefer `--trust-folder` per reviewed run and require approval before `--share-gist`.

### Settings and shell env

- **Managed settings**: [configs/copilot-settings.json](https://github.com/fmind/dot/blob/main/configs/copilot-settings.json) manages safety invariants and seeds UI, footer, autopilot, and notification defaults.
- **Folder trust store**: `~/.copilot/config.json` stores `trustedFolders` managed via `dot trust`.
- **Shell env already set**: [dot_config/mise/config.toml](https://github.com/fmind/dot/blob/main/dot_config/mise/config.toml) sets `COPILOT_DISABLE_LOGIN_SHELL_ENV=1` and `COPILOT_TELEMETRY_DISABLED=true`.
- **Zellij alerts already set**: [dot-harness](https://github.com/fmind/dot/blob/main/dot_local/bin/executable_dot-harness) sets `COPILOT_DISABLE_DESKTOP_NOTIFICATIONS=1` inside Zellij so `OSC 7501` owns alerts.
- **App installation tokens**: Pass `--disable-client-telemetry` on GitHub App installation token runs.

## Official Skills

- [CLI skills docs](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-skills)
- [Awesome Copilot](https://github.com/github/awesome-copilot) (vet before enabling)

## Documentation

- [Copilot CLI documentation](https://docs.github.com/en/copilot/how-tos/copilot-cli)
- [Command reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference)
- [Copilot CLI releases](https://github.com/github/copilot-cli/releases)
