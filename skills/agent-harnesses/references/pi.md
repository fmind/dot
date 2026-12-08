---
name: pi
description: "Operate Pi CLI sessions, managed settings and keybindings, local models, and extensions."
---

# Pi CLI

Operate Pi (`pi`) sessions. See [host-discovery](host-discovery.md) for `AGENTS.md`/skill paths, [cross-harness-agents](cross-harness-agents.md) for `~/.pi/agent/agents/`, and [notifications](notifications.md) for Zellij OSC 7501 turn attention.

## CLI & Shell Setup

- **Flags & Fish aliases**: `i` (`pi`), `-c` (`ii`), `-p` (`ipr`), `-r` (`ir`), `--mode json`, `--no-session`, `--model <provider/id>`, `--thinking <level>`, `--tools`, `--exclude-tools`, `--no-mcp`, and `pi config`.
- **Shell environment**: prepend mise shims (strip `mise/installs/*` and `__MISE_*` so workspace pins resolve via shims), disable git/gh/gcloud prompts, and set `PI_SKIP_VERSION_CHECK=1`.
- **Settings & keybindings**: configure `~/.pi/agent/settings.json` (compaction, thinking level, `defaultTools` (`+codemode`, `+grep`, `+find`, `+ls`), `defaultProjectTrust: "ask"`, `enableAnalytics: false`, `cacheWarming: "idle"`, `retry.provider.maxRetries: 0`, SHA-pinned packages reconciled by `dot sync` and checked by `dot doctor`), optional `~/.pi/agent/pi-voice.json` (`transcribeFileExposure: "deferred"`), and Zellij-safe `Alt` bindings in `~/.pi/agent/keybindings.json`.

## Local Models (`vllm-mlx`)

Keep `~/.pi/agent/models.json` unmanaged per host. On Apple Silicon (for example Qwen 4 35B-A3B), serve with matching parsers and configure `models.json` explicitly:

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

Use `llama serve` (`/login llama.cpp`, `/llama`) only for 256k+ contexts or low-bit GGUF quants on tighter RAM.

## Extensions

Pi loads personal extensions via the pinned `fmind/pi-extensions` package in `~/.pi/agent/settings.json`:

- `guard.ts` delegates to `~/.gemini/antigravity-cli/guard.py` (`~/.agents/guard-policy.json`) across `read`, `write`, `edit`, `grep`, `find`, `ls`, `transcribe_file`, `powershell`, `subagent`, and `bash` tools (fail-closed on missing/invalid engine, unsupported `powershell`, protected `subagent` cwds, `find`/`grep` globs, Pi CLI secret/config mutations, or headless confirm).
- `subagent/` spawns isolated `pi --mode json -p --no-session --no-approve --exclude-tools subagent` workers (`agentScope: "user"` by default, air-gapped built-in `research`, `--no-mcp` unless `mcp__*` is explicitly allowed, read-only default for project `.pi/agents/` omitting `tools:`, and explicit interactive approval with SHA-256 caching even when `isProjectTrusted()` is true).
- `web-search/` provides Vertex ADC `web_search` and SSRF-pinned `web_fetch`.
- `notify.ts` emits OSC 777/99 alerts outside Zellij.

## Documentation

- [Pi](https://github.com/earendil-works/pi) · [Models](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/models.md) · [Settings](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/settings.md) · [Keybindings](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/keybindings.md)
