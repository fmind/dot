---
name: api-design
description: "Design HTTP/RPC/SDK wire contracts: RFC 9457 errors, cursor pagination, idempotency, OpenAPI, SemVer, and client resilience."
---

# API & Wire Contract Design

Design HTTP, REST, RPC, webhook, and SDK wire contracts across trust boundaries before writing handlers or clients.

## Contract Defaults

### HTTP semantics and schemas

- **Safe methods and paths**: Keep `GET` and `HEAD` side-effect-free and cacheable with plural noun paths like `/v1/orders/{order_id}`.
- **Explicit units and masks**: Suffix units (`_ms`, `_bytes`, `_usd_micros`, ISO-8601 UTC) and use explicit field masks for `PATCH`.
- **Strict boundary schemas**: Validate inbound and outbound payloads with typed schemas, forbid server-owned fields, and bound string, array, and body sizes.
- **Code-first specs**: Generate OpenAPI or Protobuf contracts from live code instead of hand-maintaining duplicates.

### Errors, pagination, and evolution

- **RFC 9457 errors**: Emit `application/problem+json` per [RFC 9457](https://www.rfc-editor.org/info/rfc9457/) with accurate statuses (`400`, `401`, `403`, `404`, `409`, `422`, and `429` with `Retry-After`).
- **Never mask failures**: Never return HTTP `200` with an error body or leak tracebacks or SQL in `500` responses.
- **Bounded lists and async jobs**: Cap `List` endpoints with `max_page_size` and opaque cursors, returning `202 Accepted` plus a status URL or webhook for slow work.
- **Idempotency and concurrency**: Require `Idempotency-Key` on state-creating `POST` calls and `ETag`/`If-Match` for optimistic concurrency.
- **Hyrum's Law**: Treat every observable wire detail (status codes, field shapes, ordering) as a de facto contract once external callers exist.
- **Breaking changes**: Treat renames, removals, tighter validation, or type shifts as breaking, gate diffs, and emit `Deprecation` and `Sunset` headers first.

## Client Resilience and Egress

- **Explicit timeouts**: Set connect, TLS, header, and idle transport timeouts alongside an outer monotonic total deadline.
- **Bounded pagination**: Cap pages, records, bytes, and concurrency, stop on repeated cursors, and verify same origin (scheme, host, port) before following next links.
- **Safe retry policy**: Retry only idempotent methods on network timeouts, `429`, and `5xx`, honoring `Retry-After` and never blindly replaying write timeouts.
- **Fail closed**: Never mask `403`, truncated pages, or parse errors as empty lists, and never log credentials in URL query strings.
- **SSRF defense**: Enforce connect-time IP checks and manual redirect validation on untrusted URLs per [web-security](web-security.md#ssrf-egress).
