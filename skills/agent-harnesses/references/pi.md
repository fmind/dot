---
name: pi
description: "Operate Pi CLI sessions, managed settings and keybindings, virtual models, and extensions."
---

# Pi CLI

Operate Pi (`pi`) sessions; see [host-discovery](host-discovery.md) for `AGENTS.md`/skill paths, [cross-harness-agents](cross-harness-agents.md) for `~/.pi/agent/agents/`, and [notifications](notifications.md) for Zellij OSC 7501 turn attention.

## CLI & Shell Wrapper

- **Flags & Fish aliases**: `-p` (`pipr`), `-c` (`pic`), `-r` (`pir`), `--mode json`, `--no-session`, `--model <provider/id>`, `--thinking <level>`, `--tools`, `--exclude-tools`, `--no-mcp`, `--plan`, and `pi config`.
- **Wrapper (`dot_config/fish/functions/pi.fish`)**: prepends mise shims, strips `mise/installs/*` and `__MISE_*` state so workspace pins resolve via shims, and disables git/gh/gcloud prompts (`PI_SKIP_VERSION_CHECK=1` in mise `[env]`).

## Managed Settings & Keybindings

Edit `fmind/dot` sources before `chezmoi apply`; host model, provider, compaction, and thinking choices survive apply.

- **`modify_private_settings.json`**: seeds compaction (`8192` reserve, `12000` keepRecent), `medium` thinking, `+codemode`/`+grep`/`+find`/`+ls`, `piVim`, `quietStartup: "header"`, and `steeringMode: "all"`; enforces `cacheWarming: "idle"`, `defaultProjectTrust: "ask"`, `enableAnalytics: false`, `notices`, `retry.provider.maxRetries: 0`, `sessionShareDestination: "radius"`, `theme: "fmind"`, and pinned packages (`pi-review`, `pi-voice`, `pi-vim`).
- **`modify_private_pi-voice.json`**: absent until `/voice-settings` creates it; once present, sets `"transcribeFileExposure": "deferred"` (callable via `codemode`, zero baseline schema cost).
- **`modify_private_keybindings.json`**: Zellij-safe `Alt` bindings (`Alt+E` editor, `Alt+O` tools, `Alt+T` thinking, `Alt+U` dequeue, `Alt+C`/`Alt+Shift+C` models, `Alt+Shift+F/N/R/T` fork/new/resume/tree, `Shift+Up/Down` scroll).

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

## Managed Extensions

Under `private_dot_pi/private_agent/extensions/`:

- **`secret-guard.ts` & `bash-guard.ts`**: blocks secret paths, `.env*` (except templates), keys, `.git/` writes, and harness config/hook/extension writes across file, `lsp`, and `transcribe_file` tools (16-hop symlink cap). `bash-guard.ts` confirms interactively (failing closed headlessly) on `rm -rf`, `sudo`/`doas`, destructive git, pipe-to-shell, Zellij IPC, and secret-dir reads.
- **`lsp/`**: compact `lsp` tool (`definition`, `references`, `hover`, `symbols`, `diagnostics`) for `ty server`, `tofu-ls`, and common servers (`workspaceFolders`, `didChange`, pull diagnostics, optional `~/.pi/agent/lsp.json`, `session_shutdown` cleanup).
- **`orchestrator.ts`**: `router/orchestrator` plans on the first available cloud frontier or local `vllm-mlx`/`llama.cpp` Qwen 4 35B model, switches once after the first `edit`/`write` to a fast executor with stepped-down thinking, and routes direct calls at `low`.
- **`web-search/`**: `web_search` (Vertex AI ADC grounding, auto-resolving project via `GOOGLE_CLOUD_PROJECT`, ADC `quota_project_id`, or `gcloud config get-value project`; default `gemini-3.8-flash`) and `web_fetch` (public `https://`, DNS + IANA IP checks, 512 KB / 24k char cap).
- **`subagent/`**: isolated `pi --mode json -p --no-session --exclude-tools subagent` workers (`single`, `parallel` up to 8 tasks at concurrency 4 cloud / 1 local, `chain` with `{previous}`); ships built-in `research` and `worker` agents plus `~/.pi/agent/agents` reviewers (`agentScope: "user"` default; `.pi/agents` prompts and fails closed headlessly).
- **`copy.ts`, `handoff.ts`, `qna.ts`, & `git-checkpoint.ts`**: `/copy` copies the last reply/code block (zero tokens) or opens floating Neovim; `/handoff [--to agy] <goal>` starts a linked Pi session or an `agy` pane; `/qna` extracts `Q: `/`A: ` pairs; `git-checkpoint.ts` snapshots tracked git state (`/checkpoints`) for `/fork` restore.
- **`plan-mode/`**: `/plan`, `--plan`, or `Ctrl+Alt+P` locks tools fail-closed to `["read", "bash", "grep", "find", "ls", "lsp", "web_search", "web_fetch"]` (read-only bash allowlist), extracts `Plan:` steps, and tracks `[DONE:n]` progress (`/todos`).
- **`statusline.ts` & `notify.ts`**: `agy`-style Nerd Font footer (60%/80% context bands on <=128k windows, 35%/50% above; `/statusline`) and sanitized `OSC 777`/`OSC 99` alerts outside Zellij (native `OSC 7501` inside Zellij).

## Documentation

- [Pi](https://github.com/earendil-works/pi) · [Models](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/models.md) · [Settings](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/settings.md) · [Keybindings](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/keybindings.md)
