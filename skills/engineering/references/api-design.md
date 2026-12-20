---
name: api-design
description: "Design HTTP/RPC/SDK wire contracts: RFC 9457 errors, cursor pagination, idempotency, OpenAPI, SemVer, and client resilience."
---

# API & Wire Contract Design

Design predictable HTTP, REST, RPC, webhook, and SDK wire contracts across trust boundaries before writing handlers or clients.

## Contract Defaults

- **Resource grammar and HTTP semantics**: Keep `GET` and `HEAD` side-effect-free and cacheable with plural noun paths like `/v1/orders/{order_id}` and consistent casing.
- **Explicit units and mutations**: Suffix units clearly (`_ms`, `_bytes`, `_usd_micros`, ISO-8601 UTC), stick to standard CRUD semantics, and use explicit field masks for `PATCH`.
- **Strict boundary schemas**: Validate inbound and outbound payloads with typed schemas, forbid loose maps or extra server-owned fields, bound string/array/body sizes, and generate OpenAPI or Protobuf specs from live code.
- **Machine-readable errors**: Never return HTTP `200` with an error object or leak tracebacks or SQL in `500` bodies, emitting RFC 9457 `application/problem+json` with accurate status codes (`400`, `401`, `403`, `404`, `409`, `422`, `429` with `Retry-After`).
- **Bounded pagination and async jobs**: Cap every `List` endpoint with `max_page_size` and opaque cursors, bound batch arrays, and return `202 Accepted` with a status URL or webhook for slow work.
- **Idempotency and concurrency**: Require `Idempotency-Key` on state-creating or charging `POST` calls and `ETag`/`If-Match` for optimistic concurrency.
- **Compatibility and deprecation**: Treat renames, removals, tighter validation, or type shifts as breaking, evolve additively with OpenAPI/schema diff gates, and send `Deprecation` and `Sunset` headers before removal.

## Client Resilience and Egress

- **Explicit timeouts and deadlines**: Configure explicit connect, TLS, header, and idle transport timeouts alongside an outer monotonic total deadline.
- **Bounded pagination and retries**: Cap pages, records, response bytes, concurrency, and retry attempts, stopping immediately on repeated cursors and checking `URL.origin` before following next links.
- **Safe retry policy**: Retry only idempotent methods on network timeouts, `429`, and `5xx`, honoring `Retry-After` and never blindly replaying write timeouts.
- **Fail closed on errors**: Never mask `403`, truncated pages, or parse errors as empty lists, and never log credentials in URL query strings.
- **SSRF defense on untrusted URLs**: Enforce connect-time IP checks and manual redirect validation per [ssrf-egress](../../code-security/references/code-review/references/ssrf-egress.md).

## Documentation

- [RFC 9457 Problem Details](https://www.rfc-editor.org/info/rfc9457/)
- [Google API Improvement Proposals](https://google.aip.dev/)
- [OpenAPI Specification](https://spec.openapis.org/oas/latest.html)
- Companion guides: [python/fastapi](../../python/references/fastapi/GUIDE.md), [python/litestar](../../python/references/litestar/GUIDE.md), [python/api-client](../../python/references/api-client/GUIDE.md), [go/http-api](../../go/references/http-api/GUIDE.md), [go/api-client](../../go/references/api-client.md).
