# Request Contracts

Shared model tiers and cross-provider request invariants for [agent-frameworks](../SKILL.md). Always verify live IDs from the target provider catalog (`agy models` for `agy` CLI), never memory.

## Model tiers

| Tier     | Model IDs                                   |                                      Pricing (1M in/out) | Thinking levels                                    | Notes                                                                                              |
| -------- | ------------------------------------------- | -------------------------------------------------------: | -------------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| Default  | `gemini-helium`, `gemini-4-hydrogen`        |                                          `$1.50 / $7.50` | Helium: `MINIMAL`–`XHIGH`; Hydrogen: `LOW`–`XHIGH` | Everyday coding, agents, tool calls (`helium` efficiency default)                                  |
| Step-up  | `gemini-4-neon`                             |                                         `$3.00 / $15.00` | `LOW`, `MEDIUM`, `HIGH` (def), `XHIGH`             | GA 2026-11-18, verified enterprise on Agent Platform (no Deferred/free tier)                       |
| Frontier | `gemini-4-carbon`, `gemini-4-argon`         |                                          Carbon `$4/$20` | `LOW`, `MEDIUM` (def), `HIGH`                      | Hard reasoning, architecture, security (`argon` supports Deferred)                                 |
| Bulk     | `gemini-3.8-flash`, `gemini-3.5-flash-lite` | `$0.75 / $3.75` (promo thru 2026-12-31), `$0.30 / $2.50` | Flash: `LOW`/`MEDIUM`/`HIGH`, Lite: `MINIMAL`      | High-volume extraction (`gemini-3.8-flash` reverts to `$1.50/$7.50` on 2027-01-01; Lite: 1M / 64K) |

## Cross-provider contracts

- **Gemini 4 (`Hydrogen`, `Neon`, `Argon`, `Carbon`) & `gemini-helium`**:
  - Unified `1,048,576` input+output window with `65,536` foreground output segment (`32,768` non-streaming on Carbon). Use `v1beta1` `continuation_token` or Interactions API `background=true` for longer decodes.
  - Set `thinking_level` only (`thinking_budget` returns HTTP 400; `MINIMAL` returns HTTP 400 on `Hydrogen`/`Neon`/`Argon`/`Carbon`, whereas `gemini-helium` accepts all 5 levels from `MINIMAL` through `XHIGH`). Custom `temperature`/`top_p`/`top_k` are ignored.
  - Implicit durable caching applies at `>= 4,096` tokens (explicit caching is unsupported; set `cache_control={"mode": "off"}` on single-turn calls ahead of Jan 12, 2027 TTL controls and the `1.25x` cache-write rate). These models accept native Office (`.docx`/`.dotx`/`.doc`/`.pptx`/`.ppt`/`.xlsx`/`.xls`) and OpenDocument (`.odt`/`.odp`/`.ods`) inputs.
- **Claude 5.x (`Opus 5.5`, `Sonnet 5.5`, `Haiku 5.5`, `Fable 5.2`)**:
  - Omit sampling params and trailing assistant prefills (HTTP 400), and keep `tool_choice: {"type": "auto"}` with `strict: true` (HTTP 400 on `any` or named tool).
  - Adaptive thinking is always on: control depth via `output_config={"effort": "low"|"medium"|"high"|"xhigh"|"max"}` (`thinking={"type": "between_tools"}` on Sonnet 5.5); legacy `thinking={"type": "enabled", "budget_tokens": ...}` or `"disabled"` returns HTTP 400.
  - Keep system/tool prefixes byte-stable (`cache_control: {"type": "ephemeral"}`) and turns append-only (mutating prior turns invalidates thinking blocks with HTTP 400).
- **OpenAI (`Responses API`)**: omit legacy `chat.completions` for new reasoning or structured workloads. Use `text_format`, `reasoning={"effort": ...}`, `strict: true`, and `store=False` by default, and fail closed when `output_parsed is None`.

## Catalog references

- [Agent Platform models](https://docs.cloud.google.com/gemini/platform/models) · [Gemini choosing a model](https://aistudio.google.com/docs/choosing-a-model) · [Anthropic models](https://platform.claude.com/docs/en/models/overview) · [OpenAI models](https://developers.openai.com/api/docs/models)
