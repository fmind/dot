---
name: copilot
description: "Copilot CLI sessions, non-interactive flags, folder trust, and extensions."
---

# GitHub Copilot CLI

Operate GitHub Copilot CLI sessions safely.

[ci-cd](../../github/references/ci-cd/GUIDE.md) owns GitHub Agentic Workflows, and [agent-harnesses](../SKILL.md#workflow) owns the shared harness workflow.

## Host Controls

### Sessions and headless flags

- **Headless runs**: Pass `-s` to drop banners and chrome, and pass `--usage-output-file <file>` to record JSON token and credit telemetry even under `-p -s`.
- **Parallel and migrated runs**: Use `--fleet` for parallel subagents and `--acp` for ACP editors.
- **Workflows and sessions**: Run workflows and import sessions with the subcommands below.

```bash
copilot -p "<task>" -s --output-format json --usage-output-file usage.json
# Workflows and session migration:
copilot workflow run <workflow>
copilot sessions import <path>
```

### Permissions, hooks, and trust

- **Scopes and hooks**: Keep CLI, IDE, and cloud agent configs separate, restrict HTTP hooks in `.github/hooks/*.json` and `~/.copilot/hooks/*.json` to loopback or verified HTTPS, and vet repo hooks before trusting a folder.
- **Sandboxing**: `--sandbox` runs commands in Seatbelt on macOS 15+ or `bwrap` on Linux, managed via `/sandbox enable` and `copilot sandbox ca`.
- **Deny rules**: `--deny-tool` globs like `read(.env)`, `write(.env)`, and `shell(...)` override `--allow-all` and `--yolo`, and pair with `--deny-url`, `--disallow-temp-dir`, `--assisted-approval`, `--dynamic-retrieval`, or `--disable-builtin-mcps`.
- **Secrets handling**: Pass secret names via `--secret-env-vars=KEY1,KEY2` to strip them from shell and MCP envs and mask them in `--output-format json`, noting that echoed tool values still enter model context and history.
- **Tool approval vs folder trust**: `--allow-all-tools` and `COPILOT_ALLOW_ALL=1` approve tools only, whereas `COPILOT_ALLOW_ALL=true` also trusts cwd and loads repo skills, hooks, and MCPs.
- **Interactive defaults**: `defaultPermissionMode: "allow-all"` and `defaultMode: "autopilot"` skip the autopilot permission modal only on new interactive sessions when org `permissions.defaultMode` does not override them. The Fish `copilot` wrapper injects `--allow-all` on session launches (skipping subcommands and explicit permission/help flags) without bypassing folder trust. Prefer `--trust-folder` per reviewed run and require approval before `--share-gist`.

### Settings and shell env

- **Managed settings**: [configs/copilot-settings.json](https://github.com/fmind/dot/blob/main/configs/copilot-settings.json) manages safety and privacy invariants and seeds overridable UI, footer, autopilot, and notification defaults in `~/.copilot/settings.json`.
- **Folder trust store**: `~/.copilot/config.json` stores `trustedFolders` managed via `dot trust`.
- **Shell env already configured**: [dot_config/mise/config.toml](https://github.com/fmind/dot/blob/main/dot_config/mise/config.toml) sets `COPILOT_DISABLE_LOGIN_SHELL_ENV=1` and `COPILOT_TELEMETRY_DISABLED=true` so mise shims survive startup.
- **Zellij alerts already configured**: [dot-harness](https://github.com/fmind/dot/blob/main/dot_local/bin/executable_dot-harness) sets `COPILOT_DISABLE_DESKTOP_NOTIFICATIONS=1` inside Zellij so `OSC 7501` owns alerts.
- **App installation tokens**: Pass `--disable-client-telemetry` on GitHub App installation token runs.

## Official Skills

- [CLI skills docs](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-skills)
- [Awesome Copilot](https://github.com/github/awesome-copilot) (community-contributed, vet before enabling)

## Documentation

- [Copilot CLI documentation](https://docs.github.com/en/copilot/how-tos/copilot-cli)
- [Command reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference)
- [Copilot CLI releases](https://github.com/github/copilot-cli/releases)
