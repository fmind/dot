---
name: web-security
description: "Enforce OIDC/JWT verification, Argon2id, webhook HMAC replay defense, cookies, CSRF, security headers, SSRF, and upload bounds."
---

# Web Security, Auth & Boundaries

Apply fail-closed security contracts across HTTP APIs, browser apps, webhooks, and file uploads.

## Auth, OIDC, and Passwords

- **Pinned JWT verification**: Check signature, `exp` leeway, `iss`, and `aud` against `RS256`, `ES256`, or `EdDSA`, rejecting `alg=none`.
- **Bounded JWKS cache**: Cache provider JWKS over TLS with a short TTL (`300s`), failing `401` on fetch or key errors.
- **OAuth2 and OIDC logins**: Use authorization code plus PKCE with server-validated state nonces, keeping tokens out of unprotected client state.
- **Cloud Run and Tasks OIDC**: Prefer IAM invoker roles, or verify Google OIDC issuer, `email_verified`, exact service account email, and exact audience URL.
- **Passwords**: Hash with Argon2id, random per-user salt, and constant-time comparison, never raw SHA digests.

## Webhooks

- **Raw-body HMAC and replay defense**: Compute HMAC-SHA256 over bounded raw bytes before JSON parsing and compare in constant time.
- **Replay window**: Reject webhook timestamps outside `300s` and deduplicate delivery IDs.

## Cookies, CSRF, and Security Headers

- **Opaque session cookies**: Store only opaque session IDs or minimal HMAC-signed claims with zero PII, setting `Secure` in production, `HttpOnly`, and `SameSite=Lax`.
- **CSRF defense**: Protect every browser-facing state-changing route with framework CSRF tokens or fetch-metadata origin checks.
- **Baseline response headers**: Set `X-Content-Type-Options: nosniff`, `Referrer-Policy: strict-origin-when-cross-origin`, and `X-Frame-Options: DENY`.
- **Cross-origin headers**: Set `Cross-Origin-Opener-Policy: same-origin` (or `same-origin-allow-popups` for OAuth) and `Cross-Origin-Resource-Policy: same-origin`.
- **Permissions header**: Set `Permissions-Policy: camera=(), microphone=(), geolocation=()`.
- **Strict CSP**: Prefer per-request `'nonce-<rand>' 'strict-dynamic'` on HTML per [Strict CSP](https://csp.withgoogle.com/), adding `require-trusted-types-for 'script'` for custom DOM sinks.
- **HSTS**: Send `Strict-Transport-Security: max-age=31536000; includeSubDomains` over production HTTPS.

| Surface   | Header value                                                                                                                                                         |
| :-------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| JSON APIs | `default-src 'none'; frame-ancestors 'none'; base-uri 'none'`                                                                                                        |
| HTML apps | `default-src 'self'; script-src 'nonce-<rand>' 'strict-dynamic'; style-src 'self'; img-src 'self' data:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'` |

Static hosts without per-request headers fall back to `script-src 'self'` with Subresource Integrity.

## SSRF Egress

URL parsing alone never stops SSRF because DNS rebinding, redirects, IPv4-mapped IPv6, `%zone` literals, octal IPs, and ambient proxies bypass it.

- **Scheme, port, and host**: Allow only `https` on port `443` unless contracted otherwise, reject userinfo (`user:pass@host`), and prefer an exact hostname allowlist.
- **No ambient proxies or auto-redirects**: Disable env proxies and auto-redirects on untrusted HTTP clients.
- **Manual redirects**: Validate every `Location` hop (`<= 3`) and strip cross-origin credentials.
- **Blocked IP ranges**: Unwrap IPv4-mapped IPv6, reject non-empty zone IDs, and block [RFC 6890](https://www.rfc-editor.org/info/rfc6890/) special ranges, RFC 1918, loopback, and link-local.
- **Translation and metadata**: Block CGNAT `100.64.0.0/10`, NAT64 `64:ff9b::/96` and `64:ff9b:1::/48`, 6to4, Teredo, `169.254.169.254`, and `fd00:ec2::254`.
- **Pin DNS in the dialer**: Validate resolved IPs inside a custom connect/dial hook before connecting so TLS SNI and certificate checks stay intact.
- **Egress proxy alternative**: Route untrusted egress through a dedicated egress proxy instead.

## Limits and Uploads

- **Body caps and rate limits**: Bound request bodies before buffering and throttle abusive callers with `429` plus `Retry-After`.
- **Safe file uploads**: Cap `max_upload_bytes`, strip paths, assign server-owned keys, and check magic bytes plus extension allowlists.
- **Download isolation**: Serve downloads as `Content-Disposition: attachment` from a separate origin when possible.
