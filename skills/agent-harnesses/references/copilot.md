---
name: copilot
description: "Copilot CLI sessions, non-interactive flags, folder trust, and extensions."
---

# GitHub Copilot CLI

Operate Copilot CLI; [ci-cd](../../github/references/ci-cd/GUIDE.md) owns GitHub Agentic Workflows.

## Workflow

Follow the shared [workflow](../SKILL.md#workflow); host specifics:

- **Headless, workflows, and parallel runs**: pass `copilot -p "<task>" -s --output-format json` (`-s` drops banners/chrome; add `--usage-output-file <file>` for JSON token/credit telemetry even under `-p -s`), `--fleet` for parallel subagents, `copilot workflow run` for workflow execution, `copilot sessions import` for session migration, or `copilot --acp` for ACP editors.
- **Scopes & hooks**: keep CLI, IDE, and cloud agent configurations separate. CLI hooks live in `.github/hooks/*.json` and `~/.copilot/hooks/*.json` (supporting Claude Code event names and HTTPS/loopback HTTP hooks); vet repo hooks before trusting a folder.
- **Permissions, sandboxing & retrieval**: `--sandbox` (`/sandbox enable`, `copilot sandbox ca`) runs commands inside OS sandboxes (Seatbelt on macOS 15+, `bwrap` on Linux via MXC). `--deny-tool` (`read(.env)`, `write(.env)` globs, `shell(...)`) overrides `--allow-all`/`--yolo`; pair with `--deny-url`, `--disallow-temp-dir`, `--assisted-approval` (`COPILOT_ASSISTED_APPROVAL`), `--dynamic-retrieval skills=on|off`, `--mcp-github-auth <server=origin>`, or `--disable-builtin-mcps` as needed.
- **Keep secrets out of argv/output**: pass secret names via `--secret-env-vars=KEY1,KEY2` to strip them from shell and MCP environments and mask values in select formats (such as `--output-format json`), but note its limit—any value reaching a tool result another way still enters model context and session history.
- **Separate tool approval from folder trust**: `--allow-all-tools` (without it, `-p` denies unapproved tools) and `COPILOT_ALLOW_ALL=1` only approve tools; setting `COPILOT_ALLOW_ALL=true` also trusts cwd and loads its skills, plugins, MCP servers, and hooks. Prefer `--trust-folder` per reviewed run; `--share-gist` publishes data and requires approval.
- **Managed keys (`fmind/dot`)**: `private_dot_copilot/modify_private_settings.json` merges `~/.copilot/settings.json` (edit sources before `chezmoi apply`). It seeds `autoTier: "intelligence"`, `banner: "never"`, `contextTier: "default"`, `effortLevel: "high"`, `fusionTier: "high"`, `keepAlive: "busy"`, `model: "auto"`, and `planEffortLevel: "high"`.
- **Enforced Copilot policy & wrapper**: enforces `autopilot` (`stayInAutopilot`, `continueOnAutoMode`, `askUser`), `defaultPermissionMode: "allow-all"`, `editorMode: "vim"`, `sessionDirectoryTool`, `copyOnCodeBlockClick`, `contextManagementTools` (including subagents), `dynamicRetrieval.skills`, `toolSearch`, full `footer` telemetry, `respectGitignore`, and disables `autoUpdate`, `computer-use`, `connectors`, `ide.autoConnect`, `includeCoAuthoredBy`, `memory`, `remoteExport`, `remoteSessions`, `storeTokenPlaintext`, `sidebar`, and `tabs`. `copilot.fish` sets `COPILOT_DISABLE_LOGIN_SHELL_ENV=1` (preserving mise shims) and disables desktop notifications inside Zellij (`OSC 7501` owns alerts); `modify_lsp-config.json` merges `~/.copilot/lsp-config.json` and `dot trust` manages `"trustedFolders"` in `~/.copilot/config.json`.

## Official Skills

- [CLI skills docs](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-skills) · [Awesome Copilot](https://github.com/github/awesome-copilot) (community-contributed, not first-party; vet before enabling).

## Documentation

- [Copilot CLI documentation](https://docs.github.com/en/copilot/how-tos/copilot-cli) · [Command reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference) · [Releases](https://github.com/github/copilot-cli/releases)
