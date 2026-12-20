---
name: pi
description: "Operate Pi CLI fallback sessions, managed settings, and local models."
---

# Pi CLI

Operate Pi (`pi`) sessions. See [host-discovery](host-discovery.md) for `AGENTS.md` and skill paths, [cross-harness-agents](cross-harness-agents.md) for `~/.pi/agent/agents/`, and [notifications](notifications.md) for Zellij OSC 7501 turn attention.

## CLI & Shell Setup

- **Flags and Fish aliases**: `i` (`pi`), `-c` (`ii`), `-p` (`ipr`), `-r` (`ir`), `--mode json`, `--no-session`, `--model <provider/id>`, `--thinking <level>`, `--tools`, `--exclude-tools`, `--no-mcp`, and `pi config`.
- **Shell environment**: Prepend mise shims (strip `mise/installs/*` and `__MISE_*` so workspace pins resolve via shims), disable git, gh, and gcloud prompts, and set `PI_SKIP_VERSION_CHECK=1`.
- **Settings**: `~/.pi/agent/settings.json` (`configs/pi-settings.json`, `0600`) manages `defaultProjectTrust: "ask"`, `enableAnalytics: false`, `theme: "fmind"`, `defaultTools` (`+codemode`, `+grep`, `+find`, `+ls`), `cacheWarming: "idle"`, `compaction`, `markdown.mermaid`, `notices`, `piVim`, `quietStartup`, `autocompleteMaxVisible`, `collapseChangelog`, and `terminal.showTerminalProgress: true`. Install optional Pi packages or keybindings locally per host if needed.

## Local Models (`vllm-mlx`)

Keep `~/.pi/agent/models.json` unmanaged per host. On Apple Silicon (for example Qwen 4 35B-A3B), serve with matching parsers and configure `models.json` explicitly. Use `llama serve` (`/login llama.cpp`, `/llama`) only for 256k+ contexts or low-bit GGUF quants on tighter RAM.

```sh
vllm-mlx serve <model-id> --host 127.0.0.1 --port 8000 --reasoning-parser qwen3 --tool-call-parser qwen3_xml
```

```json
{
  "$schema": "https://pi.dev/schemas/models.schema.json",
  "providers": {
    "vllm-mlx": {
      "baseUrl": "http://127.0.0.1:8000/v1",
      "api": "openai-completions",
      "apiKey": "vllm-mlx",
      "compat": { "thinkingFormat": "qwen-chat-template", "maxTokensField": "max_tokens", "supportsStore": false },
      "models": [{
        "id": "<model-id>",
        "name": "Qwen4 35B-A3B (vllm-mlx)",
        "reasoning": true,
        "contextWindow": 131072,
        "maxTokens": 16384,
        "cost": { "input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0 },
        "samplingParams": { "temperature": 1.0, "top_p": 0.95 },
        "samplingParamsByThinkingLevel": { "off": { "temperature": 0.7, "top_p": 0.8 }, "high": { "top_k": 20 } }
      }]
    }
  }
}
```

## Optional Extensions

If you opt into `fmind/pi-extensions` locally in `~/.pi/agent/settings.json`:

- **`subagent/`**: Spawns isolated `pi --mode json -p --no-session --no-approve --exclude-tools subagent` workers (`agentScope: "user"` default, air-gapped built-in `research`, `--no-mcp` unless `mcp__*` is explicitly allowed). Defaults project `.pi/agents/` omitting `tools:` to read-only and requires explicit interactive approval with SHA-256 caching even when `isProjectTrusted()` is true.
- **`web-search/`**: Provides Vertex ADC `web_search` and SSRF-pinned `web_fetch`.
- **`notify.ts`**: Emits OSC 777/99 alerts outside Zellij.

## Documentation

- [Pi](https://github.com/earendil-works/pi)
- [Models](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/models.md)
- [Settings](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/settings.md)
- [Keybindings](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/keybindings.md)
