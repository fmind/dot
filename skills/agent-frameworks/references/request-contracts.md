# Request Contracts

Shared model tiers and cross-provider request invariants for [agent-frameworks](../SKILL.md).

Verify live model IDs, context windows, and pricing from the target provider catalog (`agy models` for `agy` CLI), never memory.

## Model tiers

| Tier     | Selection rule                                             | Use case                                   |
| -------- | ---------------------------------------------------------- | ------------------------------------------ |
| Default  | Provider's efficiency-default GA model                     | Everyday coding, agents, tool calls        |
| Step-up  | Balanced reasoning GA model verified for enterprise quotas | Complex coding, debugging, synthesis       |
| Frontier | Highest-reasoning GA model from the live catalog           | Hard architecture, security, deep research |
| Bulk     | Lowest-cost fast or lite GA model from the live catalog    | High-volume extraction and classification  |

## Cross-provider contracts

### Gemini

- **Window and long decodes**: Confirm exact input/output limits in the live catalog and use `v1beta1` `continuation_token` or Interactions API `background=true` for decodes beyond one foreground segment.
- **Thinking levels**: Pass `thinking_level` only on modern reasoning models, since legacy `thinking_budget` (and `MINIMAL` on higher tiers) returns HTTP 400.
- **Sampling params**: Custom `temperature`, `top_p`, and `top_k` values are ignored on reasoning-tuned Gemini models.
- **Prompt caching**: Implicit durable caching applies to long prefixes with no explicit setup, so set `cache_control={"mode": "off"}` on single-turn calls when write fees apply.
- **Document inputs**: Modern Gemini models accept native Office (`.docx`, `.dotx`, `.doc`, `.pptx`, `.ppt`, `.xlsx`, `.xls`) and OpenDocument (`.odt`, `.odp`, `.ods`) inputs.

### Claude

- **Sampling and prefills**: On current Claude reasoning models, omit custom sampling params and trailing assistant prefills (HTTP 400).
- **Tool choice**: Keep `tool_choice: {"type": "auto"}` with `strict: true`, since `any` or named tools return HTTP 400.
- **Adaptive thinking**: Control depth via `output_config={"effort": "low"|"medium"|"high"|"xhigh"|"max"}`, or `thinking={"type": "between_tools"}` where supported.
- **Legacy thinking params**: Never send `thinking={"type": "enabled", "budget_tokens": ...}` or `"disabled"`, which return HTTP 400.
- **Caching and turns**: Keep system and tool prefixes byte-stable (`cache_control: {"type": "ephemeral"}`) and turns append-only, since mutating prior turns invalidates thinking blocks with HTTP 400.

### OpenAI Responses API

- **Endpoint choice**: Skip legacy `chat.completions` for new reasoning or structured workloads in favor of the Responses API.
- **Request defaults**: Pass `text_format`, `reasoning={"effort": ...}`, `strict: true`, and `store=False` by default, and fail closed when `output_parsed is None`.

## Documentation

- [Agent Platform models](https://docs.cloud.google.com/gemini/platform/models)
- [Gemini choosing a model](https://aistudio.google.com/docs/choosing-a-model)
- [Anthropic models](https://platform.claude.com/docs/en/models/overview)
- [OpenAI models](https://developers.openai.com/api/docs/models)
