---
name: api-client
description: "Build hardened Go net/http clients with explicit transport timeouts, bounded reads, retries, pagination, and httptest mocks."
---

# Go HTTP API Clients

Build resilient, zero-dependency HTTP clients on `net/http` with strict timeouts, body caps, bounded pagination, and deterministic `httptest.NewServer` tests.

Shared pagination, retry, origin, and egress rules live in [engineering/api-design](../../engineering/references/api-design.md#client-resilience-and-egress).

## Hardening Defaults

### Client and transport bounds

- **Never use `http.DefaultClient`**: Build a reusable `*http.Client` with explicit `http.Transport` timeouts, connection limits, and an outer `context.WithTimeout` deadline.
- **Stdlib first for small REST APIs**: Prefer `net/http` + `encoding/json/v2` over a vendor SDK for 1 to 2 JSON endpoints so status codes and body caps stay explicit.
- **Pin IPs on untrusted URLs**: Enforce SSRF pinning in `Transport.DialContext` via `net/netip` and `Unmap()` against private, CGNAT, and NAT64 ranges, and re-validate redirects in `CheckRedirect`.
- **Propagate `ctx` and close bodies**: Build requests with `http.NewRequestWithContext`, check `resp.StatusCode`, and `defer resp.Body.Close()` immediately after checking the error.
- **Cap response bodies**: Wrap `resp.Body` with `&io.LimitedReader{R: resp.Body, N: maxBytes + 1}` before `json.UnmarshalRead` and reject when `limited.N == 0`.

### Retries, pagination, and safety

- **Bounded jittered retries**: Retry only idempotent methods (`GET`, `HEAD`, `PUT`, `DELETE`, or `POST` with `Idempotency-Key`) on timeouts, `429`, and `5xx`, honoring `Retry-After` and `ctx.Done()`.
- **Bounded cursor pagination**: Cap page count and total items with explicit loop limits, and verify next-page cursors make progress.
- **Same-origin redirects**: Go strips `Authorization` across domains, so re-check custom auth headers inside `CheckRedirect` before forwarding.
- **Secret hygiene**: Never log raw bearer tokens, auth headers, or secret query parameters.

## Testing Offline

- Use `httptest.NewServer` in `package <pkg>_test` to verify paths, headers, timeouts, `429` retries, oversized-body rejection, and malformed JSON without network access.

## Documentation

- [net/http.Client](https://pkg.go.dev/net/http#Client)
- [net/http/httptest](https://pkg.go.dev/net/http/httptest)
- [engineering/api-design](../../engineering/references/api-design.md)
- [http-api](http-api/GUIDE.md)
- [concurrency](concurrency.md)
