---
name: langextract
description: "Source-grounded extraction with LangExtract and strict validation."
---

# LangExtract

Opt-in source-grounded extraction with Google LangExtract.

[pydantic](../../python/references/pydantic.md) owns schemas and [evaluation](evaluation/GUIDE.md) owns precision and recall evaluation.

## When to Use

- **Choose LangExtract** only for long chunked documents requiring exact character-offset provenance (`char_interval`, `alignment_status`) and `lx.visualize`.
- **Prefer `google-genai` `response_schema`** for standard structured extraction, since LangExtract pulls a heavy dependency tree (`numpy`, `pandas`), imports slowly, and has high single-author bus-factor risk ([google-genai](google-genai.md)).

## Workflow

### 1. Inspect API and install

- Consult installed `langextract-usage` or `.venv/` source, adding provider extras only when needed.
- Keep `langextract` aligned with `google-genai` and `httpx2` retry compatibility and `thinking_config` passthrough.

```bash
uv add langextract
```

### 2. Author literal span examples

- Build `lx.data.ExampleData` with verbatim `Extraction.extraction_text` spans.
- Pass `prompt_validation_level=PromptValidationLevel.ERROR` (`langextract.prompt_validation`) plus `prompt_validation_strict=True` to `lx.extract`, fixing examples rather than relaxing validation.

### 3. Pin provider explicitly and disable URL auto-fetch

- Pass `language_model_params={"vertexai": True, "project": ..., "location": "global"}`, since LangExtract's `GeminiLanguageModel` adapter still expects `"vertexai": True` and rejects `enterprise=True` ([google-genai](google-genai.md)).
- Keep `fetch_urls=False` (the default), because built-in fetching has no SSRF guard and remote text should be fetched beforehand via a bounded HTTP client.

### 4. Bound execution and verify alignment

- Set `max_char_buffer`, `max_workers`, `extraction_passes=1`, and `resolver_params={"suppress_parse_errors": False}` when dropped chunks are errors (default warns and drops malformed chunks).
- Verify `char_interval` and `alignment_status` (reporting missing or `!= MATCH_EXACT` separately and deduplicating spans), inspect with `lx.io.save_annotated_documents` plus `lx.visualize`, and measure held-out precision and recall before raising `extraction_passes`.

## Gotchas

- **Alignment != factual truth**: Alignment proves span provenance only, and example validation does not guarantee recall completeness.
- **Outputs retain source text**: JSONL and HTML artifacts keep original text, so apply source privacy rules before sharing.

## Documentation

- [google/langextract](https://github.com/google/langextract)
- [langextract releases](https://github.com/google/langextract/releases)
- [langextract-usage skill](https://github.com/google/langextract/tree/main/skills/langextract-usage) (vetted per [vendor-skills](../../agent-harnesses/references/vendor-skills.md))
