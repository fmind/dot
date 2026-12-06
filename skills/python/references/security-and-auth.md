---
name: security-and-auth
description: "Implement OIDC/OAuth2, JWT, Argon2id, webhook HMAC, CSRF, and HTTP security headers."
---

# Web Security, Auth, & Boundaries

Fail-closed defaults for Python HTTP services and browser apps ([code-review](../../code-security/references/code-review/GUIDE.md) owns threat modeling and audit checks).

## OIDC, OAuth2 Login, & Password Hashing

- **Verify explicit claims with `PyJWT[crypto]`**: validate signature, `exp` (with bounded `leeway`), `iss`, and expected `aud` against a pinned explicit list `algorithms=["RS256", "ES256"]` (never trust token headers as `algorithms` and never accept `alg="none"`). Do not install both `PyJWT` and `joserfc` in one service (use `PyJWT[crypto]` for stateless Bearer JWT verification, or `joserfc` alone when `authlib` is already present).
- **OAuth2 / OIDC Relying Party & JWE**: use `authlib>=1.9.10` for authorization-code + PKCE browser logins, provider discovery, and encrypted JWE tokens, keeping PKCE verifiers and state nonces in server-validated session state. Note `authlib` already depends on `joserfc` (declare `joserfc` directly only when importing it in app code for `deptry`), supports `httpx2` natively in `authlib.integrations.httpx_client`, and ships no `py.typed` (wrap calls behind narrow typed helpers so `ty` checks boundaries).
- **Local password & secret hashing**: hash user passwords with Argon2id via `argon2-cffi>=25.1.0` directly (`ph = argon2.PasswordHasher()`, calling `ph.verify(hash, password)` and `ph.check_needs_rehash(hash)` to upgrade stale parameters transparently). Never use unmaintained `passlib` or raw SHA digests. Add `pwdlib[argon2]` only when migrating legacy bcrypt hashes alongside Argon2id.
- **Cloud Run & Cloud Tasks OIDC**: prefer IAM service-to-service invoker auth (`roles/run.invoker`) or validate Google OIDC tokens via `google-auth` (`google.oauth2.id_token.verify_oauth2_token`) checking `issuer == "https://accounts.google.com"`, `email_verified`, expected service account email, and exact service audience URL.
- **Bound JWKS fetches**: cache provider JWKS with TLS verification and short TTL (`PyJWKClient(..., cache_keys=True, lifespan=300)`), failing `401` on network/key errors.

## Webhook Signature & Replay Defense

1. **Read raw bytes before parsing JSON**: verify the MAC over exact request `await request.body()`, never re-serialized dicts.
1. **Constant-time check + replay window**: compute expected HMAC-SHA256 digest, compare via `hmac.compare_digest(expected, provided)`, and reject timestamps outside a bounded window (`abs(now - ts) <= 300`). Store delivery IDs when idempotency matters.

## Sessions, CSRF, & Security Headers

- **Cookies & CSRF**: store only opaque session IDs or HMAC-signed minimal claims, never PII or secrets in client cookies (`Secure` in production, `HttpOnly`, `SameSite=Lax`). In Django use built-in CSRF/CSP. In Litestar enable `CSRFConfig(secret=..., cookie_secure=config.environment == "production", cookie_httponly=True, cookie_samesite="lax")` and render `{{ csrf_input | safe }}` (`HX-XSRFToken` / `x-csrftoken` for HTMX).
- **Default response headers**: attach via pure ASGI middleware (avoid Litestar `after_request` closures per [litestar](litestar/GUIDE.md)):
  - `X-Content-Type-Options: nosniff`
  - `Referrer-Policy: strict-origin-when-cross-origin`
  - `X-Frame-Options: DENY`
  - `Permissions-Policy: camera=(), microphone=(), geolocation=()`
  - `Content-Security-Policy`: `default-src 'none'; frame-ancestors 'none'; base-uri 'none'` for JSON APIs, or `default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; object-src 'none'; frame-ancestors 'none'; base-uri 'self'` for HTML/HTMX browser apps (add hashes/nonces instead of `'unsafe-inline'`)
  - `Strict-Transport-Security: max-age=31536000; includeSubDomains` when `environment == "production"` over HTTPS.

## SSRF & Upload Boundaries

- **Outbound user-influenced URLs**: enforce [ssrf-egress](../../code-security/references/code-review/references/ssrf-egress.md) (`https` only, no userinfo, `trust_env=False`, re-validate redirects, check resolved DNS including `ip.ipv4_mapped`/CGNAT/NAT64, and pin the validated IP or route via an egress proxy).
- **Body caps & rate limits**: enforce explicit request-body size limits (`FastAPI(max_body_size=...)` / Litestar `request_max_body_size`) before buffering payloads, and bound abusive callers with gateway/edge rate limits or app rate-limit middleware (`429` + `Retry-After`).
- **File uploads**: enforce `max_upload_bytes` before buffering to disk, strip directory paths (`Path(filename).name`), generate server-owned storage keys, validate magic bytes + extension allowlist, and serve downloads with `Content-Disposition: attachment` from a distinct origin/bucket when possible.

## Documentation

- [OWASP Cheat Sheets](https://cheatsheetseries.owasp.org/) · [PyJWT docs](https://pyjwt.readthedocs.io/en/stable/) · [argon2-cffi](https://argon2-cffi.readthedocs.io/) · [Authlib](https://docs.authlib.org/en/latest/) · [joserfc](https://jose.authlib.org/en/)
