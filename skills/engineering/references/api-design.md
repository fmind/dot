---
name: api-design
description: "Design HTTP/RPC/SDK wire contracts: RFC 9457 errors, cursor pagination, idempotency, OpenAPI, SemVer, and client resilience."
---

# API & Wire Contract Design

Design HTTP, REST, RPC, webhook, and SDK wire contracts across trust boundaries before writing handlers or clients.

Apply the full contract below to public or external APIs, keeping small internal `ServeMux` services lean while preserving strict input bounds, error hygiene, and client resilience.

## Contract defaults

- **Explicit units and masks**: Suffix units (`_ms`, `_bytes`, `_usd_micros`, ISO-8601 UTC), using explicit field masks on `PATCH` when partial updates need disambiguation.
- **Strict boundary schemas**: Forbid server-owned fields and bound string/array/body sizes, generating OpenAPI or Protobuf specs from live code when shipping typed APIs (for example opt-in `huma/v2` or FastAPI).
- **RFC 9457 errors**: Emit `application/problem+json` per [RFC 9457](https://www.rfc-editor.org/info/rfc9457/) with `Retry-After` on `429` and zero tracebacks or SQL in `500` responses.
- **Bounded lists and async jobs**: Cap `List` endpoints with `max_page_size` and opaque cursors, returning `202 Accepted` plus a status URL or webhook for slow work.
- **Idempotency and concurrency (when earned)**: Add `Idempotency-Key` on retried or side-effecting external `POST` writes and `ETag`/`If-Match` on concurrently mutated resources.
- **Breaking changes**: Treat renames, removals, tighter validation, or type shifts as breaking, gate diffs, and emit `Deprecation` and `Sunset` headers first.

## Client resilience and egress

- **Explicit timeouts**: Set connect, TLS, header, and idle transport timeouts alongside an outer monotonic total deadline.
- **Bounded pagination**: Cap pages, records, bytes, and concurrency, stop on repeated cursors, and verify same origin (scheme, host, port) before following next links.
- **Safe retry policy**: Retry only idempotent methods on network timeouts, `429`, and `5xx`, honoring `Retry-After` and never blindly replaying write timeouts.
- **Fail closed**: Never mask `403`, truncated pages, or parse errors as empty lists, and never log credentials in URL query strings.
- **SSRF defense**: Enforce connect-time IP checks and manual redirect validation on untrusted URLs per [web-security](web-security.md#ssrf-egress).
