---
name: langextract
description: "Source-grounded extraction with LangExtract and strict validation."
---

# LangExtract

Opt-in source-grounded extraction with Google LangExtract. [pydantic](../../python/references/pydantic.md) owns schemas and [evaluation](evaluation/GUIDE.md) owns precision and recall evaluation. Use LangExtract only for long chunked documents requiring exact character-offset provenance (`char_interval`, `alignment_status`) and `lx.visualize`, preferring direct [google-genai](google-genai.md) `response_schema` for standard structured extraction (LangExtract pulls 57 deps / ~154 MiB including `numpy` and `pandas`, takes ~1.2 s to import, and has an ~84% single-author bus factor).

## Workflow

### 1. Inspect API and install

- Consult installed `langextract-usage` or `.venv/` source, adding provider extras only when needed.
- Require `langextract>=1.7.2` for `google-genai` 3.x / `httpx2` retry compatibility and `thinking_config` passthrough.

```bash
UV_MALWARE_CHECK=1 uv add --preview-features malware-check "langextract>=1.7.2"
```

### 2. Author literal span examples

- Build `lx.data.ExampleData` with verbatim `Extraction.extraction_text` spans.
- Pass `prompt_validation_level=PromptValidationLevel.ERROR` (`langextract.prompt_validation`) plus `prompt_validation_strict=True` to `lx.extract`, fixing examples rather than relaxing validation.

### 3. Pin provider explicitly and disable URL auto-fetch

- Set an approved provider and model via `language_model_params={"vertexai": True, "project": ..., "location": "global"}`, since LangExtract's `GeminiLanguageModel` adapter still expects `"vertexai": True` and rejects `google-genai` `1.74+`'s `enterprise=True` ([google-genai](google-genai.md)).
- Keep `fetch_urls=False` (the LangExtract `1.7` default), because built-in fetching has no SSRF guard and authorized remote text should be fetched beforehand via a bounded HTTP client.

### 4. Bound execution and verify alignment

- Set `max_char_buffer`, `max_workers`, `extraction_passes=1`, and `resolver_params={"suppress_parse_errors": False}` when dropped chunks are errors (default warns and drops malformed chunks).
- Verify `char_interval` and `alignment_status` (report missing or `!= MATCH_EXACT` separately and deduplicate spans), inspect via `lx.io.save_annotated_documents` plus `lx.visualize`, and measure held-out precision and recall before raising `extraction_passes`.

## Gotchas

- **Alignment != factual truth**: Alignment proves span provenance only, and example validation does not guarantee recall completeness. JSONL and HTML outputs retain source text, so apply source privacy rules.

## Documentation

- [google/langextract](https://github.com/google/langextract) ([releases](https://github.com/google/langextract/releases))
- Upstream skill: [langextract-usage](https://github.com/google/langextract/tree/main/skills/langextract-usage) ([vendor-skills](../../agent-harnesses/references/vendor-skills.md))
