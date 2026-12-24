# Local and OpenAI-Compatible Models

Run local or self-hosted models with `google-antigravity` per [local model docs](https://antigravity.google/docs/sdk/local-models/).

Note that `agy` CLI `customModelsConfig` (`gemini-api://<base_url>/models/<model>`) works only under `modelProvider: "gemini"`, never subscription auth.

## Backends

### LiteRT on-device

- **Config**: `LiteRTAgentConfig(model_path=...)` runs `.litertlm` on-device with `gpu` default, `npu`, or `cpu` backends.
- **Performance defaults**: Chain `.lightweight()` for multi-turn KV prefix caching, thought-channel streaming, and `token_threshold=40960` compaction with a 64k KV cache.
- **Vision detection**: `litert-lm` auto-detects on-device vision and supports `vision_backend` overrides of `"gpu"` or `"cpu"`.
- **Paths and headroom**: Expand `~` manually on `model_path` and `cache_dir`, create `cache_dir` first, and check disk and memory headroom via `dot doctor --headroom` before loading large local models.

### OpenAI-compatible servers

- **Targets**: `LocalOpenAIAgentConfig(model=..., base_url=...)` targets Ollama, LM Studio, or vLLM, not `litert-lm serve`.
- **Small-model preset**: Chain `.lightweight()` to populate streaming token `Usage` and latency, honor `Retry-After` on 429 or 5xx responses, and raise `AntigravityConnectionError` on non-200 HTTP errors.

```python
config = LocalOpenAIAgentConfig(
    model="<local-model>",
    base_url="http://localhost:11434/v1",
    workspaces=[workspace],
).lightweight()
```

## Authentication and limits

- **No auth header**: Verify whether the installed `LocalOpenAIAgentConfig` exposes an `api_key` field, since releases without it omit `Authorization` headers even when `OPENAI_API_KEY` is set.
- **Authenticated endpoints**: Front remote endpoints with a loopback proxy like LiteLLM that injects credentials via `dot secret` or a secret manager.
- **Scratch validation**: Test tool calls and `response_schema` in a scratch workspace before production use.
