---
name: langextract
description: "Source-grounded extraction with LangExtract and strict validation."
---

# LangExtract

Opt-in source-grounded extraction with Google LangExtract. [pydantic](../../python/references/pydantic.md) owns schemas and [evaluation](evaluation/GUIDE.md) owns precision/recall evaluation. Use LangExtract only for long chunked documents that require exact character-offset provenance (`char_interval`, `alignment_status`) and `lx.visualize`. For standard structured extraction, use direct [google-genai](google-genai.md) `response_schema` instead (LangExtract pulls 57 deps / ~154 MiB including `numpy` and `pandas`, takes ~1.2 s to import, and has an ~84% single-author bus factor).

## Workflow

1. **Inspect API & install**: consult installed `langextract-usage` or `.venv/` source. Install `UV_MALWARE_CHECK=1 uv add --preview-features malware-check "langextract>=1.7.2"` (`>=1.7.2` is required for `google-genai` 3.x / `httpx2` retry compatibility and `thinking_config` passthrough), and add provider extras only when needed.
1. **Literal span examples**: build `lx.data.ExampleData` with verbatim `Extraction.extraction_text` spans, and pass `prompt_validation_level=PromptValidationLevel.ERROR` (`langextract.prompt_validation`) + `prompt_validation_strict=True` to `lx.extract` (fix examples rather than relaxing validation).
1. **Explicit provider, no URL auto-fetch**: set an approved provider/model via `language_model_params={"vertexai": True, "project": ..., "location": "global"}` (LangExtract's `GeminiLanguageModel` adapter still expects `"vertexai": True` and rejects `google-genai` `1.74+`'s `enterprise=True` in [google-genai](google-genai.md)). Keep `fetch_urls=False` (the LangExtract `1.7` default). Built-in fetching has no SSRF guard, so fetch authorized remote text beforehand via a bounded HTTP client.
1. **Bound & surface parse errors**: set `max_char_buffer`, `max_workers`, `extraction_passes=1`, and `resolver_params={"suppress_parse_errors": False}` when dropped chunks are errors (default warns and drops malformed chunks).
1. **Check alignment & test**: verify `char_interval` and `alignment_status` (report missing/`!= MATCH_EXACT` separately and deduplicate spans). Inspect via `lx.io.save_annotated_documents` + `lx.visualize`, and measure held-out precision/recall before raising `extraction_passes`.

## Gotchas & Upstream Skill

- **Alignment != factual truth**: alignment proves span provenance only, and example validation does not guarantee recall completeness. JSONL/HTML outputs retain source text, so apply source privacy rules.
- Upstream: [google/langextract](https://github.com/google/langextract) ([langextract-usage](https://github.com/google/langextract/tree/main/skills/langextract-usage), install per [vendor-skills](../../agent-harnesses/references/vendor-skills.md)) · [Releases](https://github.com/google/langextract/releases).
