---
name: fallback-harnesses
description: "Workstation Copilot and Pi fallback deltas, managed settings, and sandboxing."
---

# Copilot & Pi Fallback Harnesses

Workstation deltas for GitHub Copilot CLI ([docs](https://docs.github.com/en/copilot/how-tos/copilot-cli)) and Pi ([repo](https://github.com/earendil-works/pi)).

Inspect live flags via `copilot --help` and `pi --help`, and see [project-setup](project-setup.md) for cross-host discovery.

## GitHub Copilot CLI

### Managed setup and trust

- **Managed settings**: `private_dot_copilot/modify_private_settings.json` manages safety invariants and seeds autopilot, vim, and notification defaults.
- **Folder trust**: `~/.copilot/config.json` stores `trustedFolders` managed via `dot trust`.
- **Wrapper**: `dot harness copilot` injects login-shell, telemetry, and Zellij alert suppression so Zellij owns turn alerts without duplicates.
- **Tool approval vs trust**: `--allow-all-tools` approves tools only, while `COPILOT_ALLOW_ALL=true` also trusts cwd.
- Prefer `--trust-folder` per reviewed run and require explicit approval before `--share-gist`.

### Sandboxing and headless runs

- **Sandboxing**: `--sandbox` runs commands in Seatbelt (macOS) or `bwrap` (Linux).
- **Deny rules**: `--deny-tool` globs (`read(.env)`, `write(.env)`, `shell(...)`) override `--allow-all` and `--yolo`.
- **Secrets**: `--secret-env-vars=KEY1,KEY2` strips secrets from child envs and JSON output (echoed stdout still enters context).
- **App tokens**: Pass `--disable-client-telemetry` on GitHub App installation token runs.

```bash
copilot -p "<task>" -s --output-format json --usage-output-file usage.json
```

## Pi CLI

### Managed setup

- **Wrapper and shortcuts**: `dot harness pi` launches Pi with clean mise shims, and shell shortcuts live in `dot_config/fish/conf.d/aliases.fish`.
- **Managed settings**: `private_dot_pi/private_agent/modify_private_settings.json` enforces safety and theme invariants in `~/.pi/agent/settings.json` (`0600`).
- **Zellij alerts**: Pi detects Zellij `OSC 7501` queries natively and supports `PI_PROGRAM_STATUS=1`.

### Local models and extensions

- Keep `~/.pi/agent/models.json` unmanaged per host (see Pi's [models](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/models.md) schema) pointing at any local OpenAI-compatible server (`http://127.0.0.1:8000/v1`).
- Optional Pi extensions add non-Zellij terminal alerts, isolated subagent workers ([subagent](../../subagent/SKILL.md)), and SSRF-pinned web fetch.
