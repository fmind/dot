---
name: pi
description: "Operate Pi CLI fallback sessions, managed settings, and local models."
---

# Pi CLI

Operate Pi (`pi`) sessions. See [host-discovery](host-discovery.md), [cross-harness-agents](cross-harness-agents.md), and [notifications](notifications.md).

## CLI & Shell Setup

| Item                                          | Purpose                                                                                                                                     |
| --------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| `i` / `ii` / `ipr` / `ir`                     | Fish abbreviations in [aliases.fish](https://github.com/fmind/dot/blob/main/dot_config/fish/conf.d/aliases.fish) for `pi`, `-c`, `-p`, `-r` |
| `--mode json`, `--no-session`                 | Machine-readable output and ephemeral sessions                                                                                              |
| `--model <provider/id>`, `--thinking <level>` | Select model and reasoning level                                                                                                            |
| `--tools`, `--exclude-tools`, `--no-mcp`      | Restrict tools and disable MCP servers                                                                                                      |
| `pi config`                                   | Inspect active Pi config                                                                                                                    |

- **Shell and version pin**: [dot-harness](https://github.com/fmind/dot/blob/main/dot_local/bin/executable_dot-harness) wraps `pi` (shims, strips `mise/installs/*` and `__MISE_*`, disables prompts/pagers), and `PI_SKIP_VERSION_CHECK=1` locks it to mise.
- **Managed settings**: [configs/pi-settings.json](https://github.com/fmind/dot/blob/main/configs/pi-settings.json) manages cache warming, trust, analytics opt-out, and theme.
- It seeds UI, compaction, tools, vim, and `terminal.showTerminalProgress: true` in `~/.pi/agent/settings.json` (`0600`).

## Local Models (`muse-inference`)

Keep `~/.pi/agent/models.json` unmanaged per host (use `llama serve` only for custom GGUFs on tighter RAM):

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

## Optional Extensions (`fmind/pi-extensions`)

- **`subagent/`**: Isolated workers per [cross-harness-agents](cross-harness-agents.md#pi).
- **`web-search/`**: Vertex ADC `web_search` and SSRF-pinned `web_fetch`.
- **`notify.ts`**: `OSC 777/99` alerts outside Zellij only.

## Documentation

- [Pi](https://github.com/earendil-works/pi)
- [Models](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/models.md)
- [Settings](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/settings.md)
- [Keybindings](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/keybindings.md)
