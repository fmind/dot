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

## Local Models (`muse-inference`)

Keep `~/.pi/agent/models.json` unmanaged per host. On Apple Silicon (M5+ with macOS 26.2+), serve Meta `Muse Glimmer 1.5` (`metal-int4-text-vision`, ExecuTorch + Helion + DFlash-2) via `muse-inference` (`~/.config/muse-inference/config.toml` + `dev.fmind.muse-inference` LaunchAgent) and configure `models.json` explicitly. Use `llama serve` (`/login llama.cpp`, `/llama`) only for custom GGUF quants on tighter RAM.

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
        "id": "glimmer_1_5",
        "name": "Muse Glimmer 1.5 30B (muse-inference)",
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

- **`subagent/`**: Spawns isolated `pi --mode json -p --no-session --no-approve --exclude-tools subagent` workers (`agentScope: "user"` default, air-gapped built-in `research`, `--no-mcp` unless `mcp__*` is explicitly allowed). Defaults project `.pi/agents/` omitting `tools:` to read-only and requires explicit interactive approval with SHA-256 caching even when `isProjectTrusted()` is true.
- **`web-search/`**: Provides Vertex ADC `web_search` and SSRF-pinned `web_fetch`.
- **`notify.ts`**: Emits OSC 777/99 alerts outside Zellij.

## Documentation

- [Pi](https://github.com/earendil-works/pi)
- [Models](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/models.md)
- [Settings](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/settings.md)
- [Keybindings](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/keybindings.md)
