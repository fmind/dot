---
name: web-security
description: "Enforce OIDC/JWT verification, Argon2id, webhook HMAC replay defense, cookies, CSRF, security headers, SSRF, and upload bounds."
---

# Web Security, Auth & Boundaries

Apply fail-closed security contracts across HTTP APIs, browser apps, webhooks, and file upload boundaries in any language.

## Auth, OIDC, and Passwords

- **Pinned JWT verification**: Validate signature, `exp` with bounded leeway, `iss`, and `aud` against an explicit algorithm allowlist such as `RS256`, `ES256`, or `EdDSA`, rejecting `alg=none`.
- **Bounded JWKS cache**: Cache provider JWKS over TLS with a short TTL such as `300s`, failing `401` on fetch or key errors.
- **OAuth2 and OIDC logins**: Use authorization code plus PKCE with server-validated state nonces, and never store tokens in unprotected client state.
- **Cloud Run and Cloud Tasks OIDC**: Prefer IAM invoker roles, or validate Google OIDC issuer, `email_verified`, exact service account email, and exact audience URL.
- **Password hashing**: Hash local passwords with Argon2id, random per-user salt, and constant-time verification, never raw SHA digests or unmaintained password wrappers.

## Webhooks

- **Verify raw bytes**: Compute HMAC-SHA256 over the exact bounded raw request body before parsing JSON, never over re-serialized objects.
- **Constant-time and replay window**: Compare digests in constant time, reject timestamps outside `300s`, and track delivery IDs for idempotency.

## Cookies, CSRF, and Security Headers

- **Opaque session cookies**: Store only opaque session IDs or minimal HMAC-signed claims with zero PII or secrets, setting `Secure` in production, `HttpOnly`, and `SameSite=Lax`.
- **CSRF defense**: Protect every browser-facing state-changing route using framework CSRF tokens or fetch-metadata origin checks.
- **Baseline response headers**: Set `X-Content-Type-Options: nosniff`, `Referrer-Policy: strict-origin-when-cross-origin`, and `X-Frame-Options: DENY`.
- **Cross-origin headers**: Set `Cross-Origin-Opener-Policy: same-origin` (or `same-origin-allow-popups` for OAuth popups) and `Cross-Origin-Resource-Policy: same-origin`.
- **Permissions header**: Set `Permissions-Policy: camera=(), microphone=(), geolocation=()`.
- **Strict CSP by response type**: Use the JSON or HTML policy below, preferring per-request `'nonce-<rand>' 'strict-dynamic'` over `'self'` on server-rendered HTML.
- **Trusted Types and HSTS**: Add `require-trusted-types-for 'script'` whenever custom JS writes DOM sinks, and set `Strict-Transport-Security: max-age=31536000; includeSubDomains` over production HTTPS.

| Surface   | Header value                                                                                                                                                         |
| :-------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| JSON APIs | `default-src 'none'; frame-ancestors 'none'; base-uri 'none'`                                                                                                        |
| HTML apps | `default-src 'self'; script-src 'nonce-<rand>' 'strict-dynamic'; style-src 'self'; img-src 'self' data:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'` |

Static hosts without per-request headers fall back to `script-src 'self'` with Subresource Integrity.

## SSRF, Limits, and Uploads

- **Outbound SSRF defense**: Enforce connect-time IP checks and manual redirect validation on user-influenced URLs per [ssrf-egress](../../code-security/references/code-review/references/ssrf-egress.md).
- **Body caps and rate limits**: Enforce request body limits before buffering and bound abusive callers with `429` plus `Retry-After`.
- **Safe file uploads**: Cap `max_upload_bytes`, strip directory paths, generate server-owned storage keys, and validate magic bytes plus extension allowlists.
- **Download isolation**: Serve downloads with `Content-Disposition: attachment` from a separate origin or bucket when possible.

## Documentation

- [OWASP Cheat Sheets](https://cheatsheetseries.owasp.org/)
- [Google Strict CSP](https://csp.withgoogle.com/)
- [Building Secure and Reliable Systems](https://sre.google/books/building-secure-reliable-systems/)
- [python/security-and-auth](../../python/references/security-and-auth.md)
- [go/security-and-auth](../../go/references/security-and-auth.md)
- [code-security/code-review](../../code-security/references/code-review/GUIDE.md)
