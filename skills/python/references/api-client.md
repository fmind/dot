---
name: api-client
description: "Build typed Python HTTPX2/HTTPX clients with bounded pagination, retries, and SSRF guards."
---

# Python HTTP API Clients

Build async, typed HTTP clients using `httpx2` (preserve `httpx` on existing customer repos) following [engineering/api-design](../../engineering/references/api-design.md#client-resilience-and-egress).

## Defaults & Guardrails

- **Lifespan client**: Own one `AsyncClient` per lifespan with explicit `httpx.Timeout(10.0, connect=5.0)` and `Limits`.
- **Parsing & sync scripts**: Parse responses into typed Pydantic/`msgspec` models, or prefer `urllib.request` for 1 to 2 simple sync script calls.
- **SSRF & egress safety**: Pass `trust_env=False` and `follow_redirects=False` on untrusted targets per [engineering/web-security](../../engineering/references/web-security.md#ssrf-egress).
- **Manual redirects**: Validate every redirect `Location` hop manually (`<= 3`).
- **Bounded pagination**: Cap pages, items, and bytes, stop on repeated cursors, and verify same origin on next links.
- **Idempotent retries**: Retry only idempotent methods on network timeouts, `429`, and `5xx` honoring `Retry-After` (never retry write timeouts).
- **Safe logging**: Log method, host, path, status, and elapsed duration only, never query strings or auth headers.
- **Offline tests**: Test headers, pagination caps, retries, `403`/parse fail-closed behavior, and malformed JSON via `httpx.MockTransport` with zero live network calls.
