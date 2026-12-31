---
name: web-security
description: "Enforce OIDC/JWT verification, Argon2id, webhook HMAC replay defense, cookies, CSRF, security headers, SSRF, and upload bounds."
---

# Web Security, Auth & Boundaries

Apply fail-closed security contracts across HTTP APIs, browser apps, webhooks, and file uploads.

## Auth, OIDC, webhooks & passwords

- **Pinned JWT & JWKS**: Verify signature, `exp` leeway, `iss`, and `aud` against `RS256`, `ES256`, or `EdDSA` (reject `alg=none`), caching provider JWKS over TLS with a `300s` TTL and failing `401` on errors.
- **Cloud Run and Tasks OIDC**: Prefer IAM invoker roles, or verify Google OIDC issuer, `email_verified`, exact service account email, and exact audience URL.
- **Passwords**: Hash with Argon2id (random per-user salt, constant-time compare).
- **Webhooks**: Compute raw-body HMAC-SHA256 over bounded bytes before JSON parsing (constant-time compare), reject timestamps outside `300s`, and deduplicate delivery IDs.

## Cookies & security headers

- **Opaque session cookies**: Store only opaque session IDs or minimal HMAC-signed claims with zero PII (`Secure` in prod, `HttpOnly`, `SameSite=Lax`), paired with CSRF tokens or fetch-metadata checks on state-changing routes.
- **Baseline response headers**: Set `X-Content-Type-Options: nosniff`, `Referrer-Policy: strict-origin-when-cross-origin`, `X-Frame-Options: DENY`, and `Permissions-Policy: camera=(), microphone=(), geolocation=()`.
- **Isolation and HSTS headers**: Set `Cross-Origin-Opener-Policy: same-origin` (or `same-origin-allow-popups` for OAuth), `Cross-Origin-Resource-Policy: same-origin`, and production HTTPS `Strict-Transport-Security: max-age=31536000; includeSubDomains`.
- **Strict CSP**: Prefer per-request `'nonce-<rand>' 'strict-dynamic'` on HTML per [Strict CSP](https://csp.withgoogle.com/), adding `require-trusted-types-for 'script'` for custom DOM sinks (static hosts fall back to `script-src 'self'` with SRI).

| Surface   | Header value                                                                                                                                                         |
| :-------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| JSON APIs | `default-src 'none'; frame-ancestors 'none'; base-uri 'none'`                                                                                                        |
| HTML apps | `default-src 'self'; script-src 'nonce-<rand>' 'strict-dynamic'; style-src 'self'; img-src 'self' data:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'` |

## SSRF egress

URL parsing alone never stops SSRF because DNS rebinding, redirects, IPv4-mapped IPv6, `%zone` literals, octal IPs, and ambient proxies bypass it.

- **Scheme, port, and host**: Allow only `https` on port `443` unless contracted otherwise, reject userinfo (`user:pass@host`), prefer an exact hostname allowlist, disable env proxies and auto-redirects, validate every `Location` hop (`<= 3`), and strip cross-origin credentials.
- **Blocked IP ranges**: Unwrap IPv4-mapped IPv6, reject non-empty zone IDs, and block [RFC 6890](https://www.rfc-editor.org/info/rfc6890/) special ranges, RFC 1918, loopback, link-local, CGNAT `100.64.0.0/10`, NAT64 `64:ff9b::/96` and `64:ff9b:1::/48`, 6to4, Teredo, `169.254.169.254`, and `fd00:ec2::254`.
- **Pin DNS in the dialer**: Validate resolved IPs inside a custom connect/dial hook before connecting so TLS SNI and certificate checks stay intact, or route untrusted egress through a dedicated egress proxy.

## Limits and uploads

- **Uploads & bounds**: Cap request bodies before buffering, enforce `max_upload_bytes`, strip paths, assign server-owned keys, check magic bytes plus extension allowlists, and serve downloads as `Content-Disposition: attachment` from a separate origin when possible.
