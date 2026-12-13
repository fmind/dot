---
name: api-design
description: "Design HTTP/RPC/SDK wire contracts: RFC 9457 errors, cursor pagination, idempotency, OpenAPI, and SemVer."
---

# API & Wire Contract Design

Design predictable HTTP, REST, RPC, webhook, and SDK wire contracts across trust boundaries before writing handlers. Pair implementation with [fastapi](fastapi/GUIDE.md) (default), [litestar](litestar/GUIDE.md), [pydantic](pydantic.md), and [security-and-auth](security-and-auth.md).

## Contract Defaults

- **Resource grammar and HTTP semantics**: Keep `GET` and `HEAD` side-effect-free and cacheable with plural noun paths (`/v1/orders/{order_id}`) and consistent casing (`snake_case` or `camelCase`). Use explicit units (`_ms`, `_bytes`, `_usd_micros`, ISO-8601 UTC), standard `Get`/`List`/`Create`/`Update`/`Delete` semantics, and explicit field masks for `PATCH`.
- **Strict boundary schemas**: Validate inbound and outbound payloads with typed [Pydantic](pydantic.md) models (forbid loose `dict`/`Any` and extra server-owned fields against mass assignment), bound string lengths, array sizes, and request payloads, and generate OpenAPI or Protobuf specs from live code.
- **Machine-readable errors (RFC 9457)**: Never return HTTP `200` with `{"error": "..."}` or leak tracebacks or SQL in `500` bodies. Emit `application/problem+json` (`type`, `title`, `status`, `detail`, `instance`) with accurate status codes (`400`/`422`, `401`, `403`, `404`, `409`, `429` with `Retry-After`).
- **Bounded pagination and async jobs**: Cap every `List` endpoint with `max_page_size` and opaque cursors (avoid deep `OFFSET`), bound batch arrays, and return `202 Accepted` with a status URL or webhook for slow work.
- **Idempotency, concurrency, and webhooks**: Require `Idempotency-Key` on state-creating or charging `POST`s and `ETag`/`If-Match` (or version fields) for optimistic concurrency, and verify timestamped HMAC signatures with a tight replay window on webhooks ([security-and-auth](security-and-auth.md)).
- **Compatibility and deprecation**: Treat field renames or removals, tighter validation, type or nullability shifts, or reused Protobuf tags without `reserved` as breaking. Evolve additively, gate CI with OpenAPI or schema diffs, and publish `Deprecation` and `Sunset` headers plus dual-read/dual-write windows before removal.

## Documentation

- [RFC 9457 Problem Details](https://www.rfc-editor.org/info/rfc9457/)
- [Google API Improvement Proposals (AIP)](https://google.aip.dev/)
- [OpenAPI Specification](https://spec.openapis.org/oas/latest.html)
- Companion skills: [fastapi](fastapi/GUIDE.md), [litestar](litestar/GUIDE.md), [api-client](api-client/GUIDE.md), [pydantic](pydantic.md), [security-and-auth](security-and-auth.md).
