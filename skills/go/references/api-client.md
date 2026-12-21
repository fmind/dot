---
name: api-client
description: "Build hardened Go net/http clients with explicit transport timeouts, bounded reads, retries, pagination, and httptest mocks."
---

# Go HTTP API Clients

Build resilient, zero-dependency HTTP clients on `net/http` with strict timeouts, body caps, bounded pagination, and deterministic `httptest.NewServer` tests.

Shared pagination, retry, origin, and egress rules live in [engineering/api-design](../../engineering/references/api-design.md#client-resilience-and-egress).

## Hardening Defaults

### Client and transport bounds

- **Never use `http.DefaultClient`**: Construct a reusable `*http.Client` with explicit `http.Transport` bounds (`DialContext` timeout, `TLSHandshakeTimeout`, `ResponseHeaderTimeout`, `IdleConnTimeout`, `MaxIdleConnsPerHost`, `MaxConnsPerHost`) and an outer `context.WithTimeout` total deadline.
- **Pin IPs on untrusted URLs**: Enforce SSRF IP pinning inside `Transport.DialContext` (`net/netip` + `Unmap()` checking private, CGNAT, and NAT64 ranges) and re-validate redirects inside `CheckRedirect`.
- **Always propagate `ctx` and close bodies**: Build requests via `http.NewRequestWithContext(ctx, ...)`, check `resp.StatusCode` explicitly, and pair `defer resp.Body.Close()` right after the error check (draining unread bytes only when small and reusing connections).
- **Cap response bodies**: Wrap `resp.Body` with `limited := &io.LimitedReader{R: resp.Body, N: maxBytes + 1}` before `json.UnmarshalRead` and reject the response when `limited.N == 0` so hostile or runaway bodies cannot exhaust memory or silently truncate.

### Retries, pagination, and safety

- **Bounded jittered retries**: Retry only idempotent methods (`GET`, `HEAD`, `PUT`, `DELETE`, or `POST` with `Idempotency-Key`) on network timeouts, `429`, and `5xx`, honoring `Retry-After` and `ctx.Done()`.
- **Bounded cursor pagination**: Cap both page count and total items with explicit loop limits, validating next-page cursors make progress so server bugs never loop forever.
- **Same-origin redirects and secret hygiene**: Validate redirects before forwarding `Authorization` headers (Go strips `Authorization` on cross-domain redirects, verify custom auth headers explicitly), and never log raw tokens or query secrets.

## Testing Offline

- Spin up `httptest.NewServer` in `package <pkg>_test` to verify exact request paths, headers, timeouts, `429` retry honoring, oversized-body rejection, and malformed JSON handling without network access.

## Documentation

- [net/http.Client](https://pkg.go.dev/net/http#Client)
- [net/http/httptest](https://pkg.go.dev/net/http/httptest)
- Companion guides: [engineering/api-design](../../engineering/references/api-design.md), [http-api](http-api/GUIDE.md), [concurrency](concurrency.md).
