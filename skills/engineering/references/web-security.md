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
- **Strict CSP**: Prefer per-request `'nonce-<rand>' 'strict-dynamic'` on HTML per [Strict CSP](https://csp.withgoogle.com/).
- **Trusted Types**: Add `require-trusted-types-for 'script'` when custom JS writes DOM sinks.
- **HSTS**: Send `Strict-Transport-Security: max-age=31536000; includeSubDomains` over production HTTPS.

| Surface   | Header value                                                                                                                                                         |
| :-------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| JSON APIs | `default-src 'none'; frame-ancestors 'none'; base-uri 'none'`                                                                                                        |
| HTML apps | `default-src 'self'; script-src 'nonce-<rand>' 'strict-dynamic'; style-src 'self'; img-src 'self' data:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'` |

Static hosts without per-request headers fall back to `script-src 'self'` with Subresource Integrity.

## SSRF Egress

URL parsing with `urllib.parse.urlsplit` never stops SSRF.

DNS rebinding, redirects, mapped or translated IPv6, `%zone` literals, octal or decimal IPs, and ambient `HTTP_PROXY` bypass it.

- **Scheme, port, and host**: Allow only `https` on port `443` unless contracted otherwise, reject userinfo (`user:pass@host`), and prefer an exact hostname allowlist.
- **No proxies or auto-redirects**: Set `trust_env=False` and `follow_redirects=False` on `httpx2` and `httpx` per [api-client](../../python/references/api-client.md).
- **Manual redirects**: If required, validate every `Location` hop (`<= 3`), strip cross-origin credentials, and bound timeouts plus streamed bytes.
- **Do not trust Python `ip.is_global`**: It marks `::/96`, `::ffff:0:0:0/96`, `fec0::/10`, and global-prefix `%zone` addresses as `is_global=True`.
- **Blocked IP ranges**: Reject non-empty `scope_id`, unwrap `ip.ipv4_mapped`, and block `%zone`, [RFC 6890](https://www.rfc-editor.org/info/rfc6890/) special ranges, RFC 1918, loopback, and link-local.
- **Translation and metadata**: Block CGNAT `100.64.0.0/10`, NAT64 `64:ff9b::/96` and `64:ff9b:1::/48`, 6to4, Teredo, `169.254.169.254`, and `fd00:ec2::254`.
- **Pin DNS in the dialer**: Validate IPs in a custom `httpcore2` `connect_tcp` dialer on `transport._pool._network_backend` (`TLSv1_2` min) to keep SNI and cert checks.
- **Go dialer**: Enforce `net/netip` checks (`Unmap()`, zone, RFC 6890, metadata) in a custom `http.Transport.DialContext` returning the pinned IP connection.
- **Verify or isolate**: Test private, loopback, and IPv6-mapped rejection, or route untrusted fetches through an L3/L4 egress proxy enforcing the same blocklist.

## Limits and Uploads

- **Body caps and rate limits**: Bound request bodies before buffering and throttle abusive callers with `429` plus `Retry-After`.
- **Safe file uploads**: Cap `max_upload_bytes`, strip paths, assign server-owned keys, and check magic bytes plus extension allowlists.
- **Download isolation**: Serve downloads as `Content-Disposition: attachment` from a separate origin when possible.
