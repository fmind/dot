---
name: pi
description: "Operate Pi CLI fallback sessions, managed settings, and local models."
---

# Pi CLI

Operate Pi (`pi`) sessions.

See [host-discovery](host-discovery.md) for `AGENTS.md` and skill paths, [cross-harness-agents](cross-harness-agents.md) for `~/.pi/agent/agents/`, and [notifications](notifications.md) for Zellij `OSC 7501` turn attention.

## CLI & Shell Setup

### Abbreviations and flags

| Item                                          | Purpose                                                                                                                                                  |
| --------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `i` / `ii` / `ipr` / `ir`                     | Fish abbreviations (`abbr`) in [aliases.fish](https://github.com/fmind/dot/blob/main/dot_config/fish/conf.d/aliases.fish) for `pi`, `-c`, `-p`, and `-r` |
| `--mode json`, `--no-session`                 | Machine-readable output and ephemeral sessions                                                                                                           |
| `--model <provider/id>`, `--thinking <level>` | Select model and reasoning level                                                                                                                         |
| `--tools`, `--exclude-tools`, `--no-mcp`      | Restrict available tools and disable MCP servers                                                                                                         |
| `pi config`                                   | Inspect active Pi configuration                                                                                                                          |

### Shell environment and settings

- **Automated shell setup**: [config.fish](https://github.com/fmind/dot/blob/main/dot_config/fish/config.fish) wraps `pi` via [dot-harness](https://github.com/fmind/dot/blob/main/dot_local/bin/executable_dot-harness) to prepend mise shims, strip `mise/installs/*` and `__MISE_*`, and disable CLI prompts and pagers.
- **Automated version pin**: [dot_config/mise/config.toml](https://github.com/fmind/dot/blob/main/dot_config/mise/config.toml) sets `PI_SKIP_VERSION_CHECK=1` so Pi stays on the mise-locked build.
- **Managed settings**: [configs/pi-settings.json](https://github.com/fmind/dot/blob/main/configs/pi-settings.json) manages cache warming, project trust prompts, analytics opt-out, and theme under `managed`, and seeds UI, compaction, default tools, notices, vim, and `terminal.showTerminalProgress: true` under `defaults` in `~/.pi/agent/settings.json` (`0600`).
- **Host overrides**: Install optional Pi packages or keybindings locally per host if needed.

## Local Models (`muse-inference`)

Keep `~/.pi/agent/models.json` unmanaged per host.

The example below targets Apple Silicon serving a local model via `muse-inference` (`~/.config/muse-inference/config.toml` and `dev.fmind.muse-inference` LaunchAgent).

Use `llama serve` (`/login llama.cpp`, `/llama`) only for custom GGUF quants on tighter RAM.

```sh
muse-inference serve --config ~/.config/muse-inference/config.toml
```

```json
{
  "$schema": "https://pi.dev/schemas/models.schema.json",
  "providers": {
    "muse": {
      "baseUrl": "http://127.0.0.1:8000/v1",
      "api": "openai-completions",
      "apiKey": "muse",
      "compat": { "maxTokensField": "max_tokens", "supportsReasoningEffort": true, "thinkingFormat": "openai" },
      "models": [{
        "id": "<model-id>",
        "name": "<Model Name> (muse-inference)",
        "reasoning": true,
        "thinkingLevelMap": { "minimal": "low", "low": "low", "medium": "medium", "high": "high", "xhigh": "xhigh" },
        "input": ["text", "image"],
        "contextWindow": 131072,
        "maxTokens": 16384,
        "cost": { "input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0 },
        "samplingParams": { "temperature": 1.0, "top_p": 0.95, "top_k": 64 }
      }]
    }
  }
}
```

## Optional Extensions

If you opt into `fmind/pi-extensions` locally in `~/.pi/agent/settings.json`:

- **`subagent/`**: Spawns isolated subagent workers per the tool boundaries and trust-approval rules in [cross-harness-agents](cross-harness-agents.md#pi).
- **`web-search/`**: Provides Vertex ADC `web_search` and SSRF-pinned `web_fetch`.
- **`notify.ts`**: Emits `OSC 777/99` alerts outside Zellij and skips them inside Zellij.

## Documentation

- [Pi](https://github.com/earendil-works/pi)
- [Models](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/models.md)
- [Settings](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/settings.md)
- [Keybindings](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/keybindings.md)
