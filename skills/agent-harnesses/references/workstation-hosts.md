---
name: workstation-hosts
description: "Configure workstation Antigravity (agy), Copilot, and Pi managed settings, shared server, sandboxing, and maintenance."
---

# Workstation Agent Harnesses (`agy`, Copilot, Pi)

Workstation-specific `fmind/dot` config and ops for Antigravity (`agy`), GitHub Copilot CLI ([docs](https://docs.github.com/en/copilot/how-tos/copilot-cli)), and Pi ([repo](https://github.com/earendil-works/pi)).

Use built-in `antigravity-guide` and `agy-customizations` for upstream `agy` internals, live `--help` for Copilot and Pi flags, [project-setup](project-setup.md) for cross-host discovery, and [headless-review](../../subagent/references/headless-review.md) for structured reviews.

## Shared workstation wiring

- **Managed settings**: `chezmoi apply` merges defaults into `~/.gemini/antigravity-cli/{settings,keybindings}.json`, `~/.gemini/config/config.json`, `~/.copilot/settings.json`, and `0600` `~/.pi/agent/settings.json`.
- **Never edit state blobs**: Keep `antigravity_state.pbtxt` untouched by hand.
- **Wrapper & env**: Fish wrappers and systemd's `antigravity-cli-daemon` delegate `agy`, `copilot`, and `pi` through `~/.local/libexec/agent-exec` with clean global mise shims and shared `~/.config/agent-env` non-interactive defaults.
- **Zellij turn alerts**: `dot_config/zellij/config.kdl` handles `OSC 7501` turn attention and Ghostty forwarding natively (Pi detects `OSC 7501` natively with `PI_PROGRAM_STATUS=1`, and the Copilot wrapper suppresses duplicate alerts).

## Antigravity (`agy`)

- **Auth & ephemeral overrides**: Keep subscription sign-in (`agy login --status`), avoid `"modelProvider": "gemini"` unless GCP billing is intended, and prefer CLI flags (`--model`, `--effort`, `--mode`, `--add-dir`, `-i`, `--settings`) over persistent edits.
- **Denied secret paths**: Managed `permissions.deny` blocks agent reads on `~/.config/fnox`, `~/.private.fish`, `~/.ssh`, and exact root `.env`, `.env.local`, and `fnox.local.toml`, while `read_file(...)` matches directories without wildcards (missing `.env.staging` or nested `.env`).
- **Scoped secrets and sandboxes**: Use `fnox exec --only` for scoped secrets and OS/container isolation or `fnox proxy run --sandbox` for multi-tenant boundaries (`unsandboxed(...)` is business/enterprise only).
- **Hook execution**: `~/.gemini/config/hooks.json` (`0600`) and `.agents/hooks.json` block until exit and fail open on crash, so gate brain `SessionStart` hooks on canonicalized `realpath` under trusted tenant roots.
- **Shared server**: `sharedServer: "auto-start"` attaches tabs to `antigravity-cli-daemon` or `agy server`, with `agy agentview` for offline inspection and `agy --hub` on port `4400`.
- **Remote Control**: `agy remote-control status|start|stop` requires subscription or org auth (exits `2` under `GEMINI_API_KEY`) and uses workspaces seeded under `private_dot_gemini/private_config/projects/`.
- **Pinned updates**: `dot_config/mise/config.toml` pins `agy` with `AGY_CLI_DISABLE_AUTO_UPDATE=true` (remove `~/.gemini/antigravity-cli/updater/update.lock` to re-enable auto-updates).
- **Daemon update timer**: Linux `antigravity-cli-daemon-update.timer` restarts stale binaries only at zero active turns.
- **Custom agents**: Global reviewer roles live in `~/.gemini/config/agents/` per [subagent](../../subagent/SKILL.md), and `agy agent` lists global roles only (inspect `.agents/agents/` via `/agents` or `agy --agent <role>`).

```bash
agy server status
agy server restart --wait
agy conversations clean --dry-run --older-than 30d --keep-recent 20
```

## GitHub Copilot CLI

- **Trusted folders**: `~/.copilot/config.json` stores `trustedFolders` managed via `dot trust`.
- **Tool approval scope**: `--allow-all-tools` approves tools only while `COPILOT_ALLOW_ALL=true` also trusts cwd, so prefer `--trust-folder` per reviewed run and require approval before `--share-gist`.
- **Sandboxing & deny globs**: `--sandbox` runs commands in Seatbelt (macOS) or `bwrap` (Linux), and `--deny-tool` globs (`read(.env)`, `write(.env)`, `shell(...)`) override `--allow-all` and `--yolo`.
- **Secret and telemetry flags**: `--secret-env-vars=KEY1,KEY2` strips secrets from child envs and JSON output (echoed stdout still enters context), and GitHub App installation token runs require `--disable-client-telemetry`.

```bash
copilot -p "<task>" -s --output-format json --usage-output-file usage.json
```

## Pi CLI

- Keep `~/.pi/agent/models.json` unmanaged per host (see Pi's [models configuration](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/models-configuration.md) schema) pointing at any local OpenAI-compatible server (`http://127.0.0.1:8000/v1`).
