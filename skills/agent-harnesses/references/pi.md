---
name: pi
description: "Operate Pi CLI sessions, managed settings and keybindings, virtual models, and extensions."
---

# Pi CLI

Operate Pi (`pi`) sessions; see [host-discovery](host-discovery.md) for `AGENTS.md`/skill paths, [cross-harness-agents](cross-harness-agents.md) for `~/.pi/agent/agents/`, and [notifications](notifications.md) for Zellij OSC 7501 turn attention.

## CLI & Shell Wrapper

- **Session & print flags**: `pi -p` (`--print`, Fish `pipr`), `pi -c` (`--continue`, Fish `pic`), `pi -r` (`--resume`, Fish `pir`), `--mode json`, `--no-session`, `--model <provider/id>`, `--thinking <level>`, `--tools <list>`, `--exclude-tools <list>`, `--no-mcp`, `--plan` (from `plan-mode`), and `pi config`.
- **Fish wrapper (`dot_config/fish/functions/pi.fish`)**: prepends `~/.local/share/mise/shims`, strips `mise/installs/*` and `__MISE_*` hook state so workspace pins resolve via shims, and sets `GIT_TERMINAL_PROMPT=0`, `GH_PROMPT_DISABLED=1`, and `CLOUDSDK_CORE_DISABLE_PROMPTS=1` (`PI_SKIP_VERSION_CHECK=1` in mise `[env]`).

## Managed Settings & Keybindings

Edit `fmind/dot` sources before `chezmoi apply`; host `model`, `provider`, and thinking choices survive apply.

- **`modify_private_settings.json` (`~/.pi/agent/settings.json`)**:
  - **`$defaults`**: `autocompleteMaxVisible: 12`, `defaultThinkingLevel: "medium"`, `defaultTools: ["+codemode", "+grep", "+find", "+ls"]` (`+codemode` adds batched code execution alongside search/list tools), `piVim` (`clipboardMirror: "yank"`, `cursorShape`, `labelPosition: "bottom-right"`, `modeColors`), and `quietStartup: "header"`.
  - **`$managedConfig`**: `cacheWarming: "idle"`, `collapseChangelog: true`, `defaultProjectTrust: "ask"`, `enableAnalytics: false`, `markdown.mermaid: "streaming"`, `notices` (`cacheMisses`, `cacheWarming`, `compactionCosts`, `reasoningDrops`: `true`), `retry` (`enabled: true`, `provider.maxRetries: 0`), `sessionShareDestination: "radius"`, `terminal.showTerminalProgress: true`, `theme: "fmind"`, plus pinned git packages (`pi-diet-lsp`, `pi-review`, `pi-voice`, `pi-vim`).
- **`modify_private_keybindings.json` (`~/.pi/agent/keybindings.json`)**: sets Zellij-safe `Alt` bindings matching `agy` (`Alt+E` external editor, `Alt+O` expand tools — intentionally overrides `pi-vim`'s Insert `Alt+O`, `Alt+T` toggle thinking, `Alt+U` dequeue, `Alt+C`/`Alt+Shift+C` model cycling, `Alt+Shift+F/N/R/T` fork/new/resume/tree, `Shift+Up/Down` half-page scroll). Set `{"transcribeTool": "deferred"}` in unmanaged `~/.pi/agent/pi-voice.json` if you want `pi-voice` schema deferred out of baseline tool context.
- **`pi-diet-lsp/config.json`**: configures `pi-diet-lsp` (`showStatus: false`; Python `ty server`, `basedpyright-langserver`, `pyright-langserver`; OpenTofu `tofu-ls serve`).

## Managed Extensions

Custom extensions live under `private_dot_pi/private_agent/extensions/`:

- **`secret-guard.ts`**: intercepts `read`, `edit`, `write`, `grep`, `find`, and `ls` (`tool_call`), resolving `~`, relative paths, and symlinks (failing closed past 16 hops) to block credential stores, local `dot.*.yaml`/`git/config.*` profiles, shell histories, `.env*` (allowing `.env.example`/`.sample`/`.template`/`.dist`), `.pem`/`.key`/`.p12`/`.pfx` files, direct `.git/` edits, and writes to harness configs/extensions without prompting on normal repo files.
- **`orchestrator.ts`**: registers virtual model `router/orchestrator` (`512K` context, `65,536` max tokens); plans on the first available authenticated physical frontier candidate (such as `gemini-4-neon`, `gemini-4-carbon`, `gemini-4-argon`, or `claude-opus-5-5`), switches once after the first successful `edit`/`write` to a fast executor (`gemini-4-hydrogen`, `gemini-3.8-flash`, `claude-sonnet-5-5`, `gemma-4-26b-a4b`) with stepped-down thinking, and routes direct calls at `low` thinking.
- **`web-search.ts`**: registers `web_search` (Google Search grounding via Vertex AI ADC `GOOGLE_CLOUD_PROJECT` or `GEMINI_API_KEY`; `PI_WEB_SEARCH_MODEL` defaults to `gemini-3.8-flash`, recording usage via `pi.appendUsage()`) and `web_fetch` (public `https://` URLs with manual redirect validation, pre-connect DNS + full IANA special-use IP checks, and streaming byte cap at 512 KB / 24k chars).
- **`subagent` (`subagent/index.ts`)**: spawns isolated `pi --mode json -p --no-session --exclude-tools subagent` workers in `single` (`agent` + `task`), `parallel` (`tasks`, up to 8 tasks at concurrency 4), or `chain` (`{previous}` placeholder) modes. Default `agentScope: "user"` reads `~/.pi/agent/agents`; `"both"` or `"project"` reads `.pi/agents` and always prompts (failing closed headlessly) when untrusted.
- **`handoff.ts` & `qna.ts`**: `/handoff <goal>` summarizes the branch (respecting latest compaction) via the active model for editor review and opens a linked child session; `/qna` extracts questions from the last assistant turn as `Q: `/`A: ` pairs in the editor.
- **`plan-mode` (`plan-mode/index.ts`)**: `/plan`, `--plan`, or `Ctrl+Alt+P` restricts active tools strictly to `["read", "bash", "grep", "find", "ls"]` (enforced fail-closed in `tool_call`, blocking `edit`, `write`, `codemode`, `subagent`, and shell metacharacters/exec flags), extracts `Plan:` steps, prompts to execute/stay/refine, and tracks `[DONE:n]` steps (`/todos`).
- **`statusline.ts` & `notify.ts`**: `statusline.ts` renders an `agy`-style Nerd Font footer (including `orchestrator → <model>` routed model visibility) and title (`✳` idle, `◐` working/thinking, `⚠` needs input; toggle via `/statusline`); `notify.ts` emits sanitized `OSC 777`/`OSC 99` outside Zellij (deferring to Pi's native `OSC 7501` inside Zellij).

## Documentation

- [Pi](https://github.com/earendil-works/pi) · [Settings](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/settings.md) · [Keybindings](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/keybindings.md)
