---
name: security-and-auth
description: "Implement OIDC/OAuth2, JWT, Argon2id, webhook HMAC, CSRF, and HTTP security headers."
---

# Web Security, Auth, & Boundaries

Fail-closed defaults for Python HTTP services and browser apps. [code-review](../../code-security/references/code-review/GUIDE.md) owns threat modeling and audit checks.

## OIDC, OAuth2 Login, & Password Hashing

- **Verify explicit claims with `PyJWT[crypto]`**: Validate signature, `exp` (with bounded `leeway`), `iss`, and expected `aud` against a pinned explicit list `algorithms=["RS256", "ES256"]` (never trust token headers as `algorithms` or accept `alg="none"`). Do not install both `PyJWT` and `joserfc` in one service (use `PyJWT[crypto]` for stateless Bearer JWT verification, or `joserfc` alone when `authlib` is already present).
- **OAuth2 / OIDC Relying Party and JWE**: Use `authlib>=1.9.11` (patching GHSA-2c3j-qwxw-7hg9) for authorization-code plus PKCE browser logins, discovery, and encrypted JWE tokens, keeping PKCE verifiers and state nonces in server-validated session state. Declare `joserfc` directly when imported, use `authlib.integrations.httpx_client` for `httpx2`, and wrap calls behind narrow typed helpers or add `types-Authlib[httpx2]` (`authlib` ships no `py.typed`).
- **Local password and secret hashing**: Hash passwords with Argon2id via `argon2-cffi` directly (`ph = argon2.PasswordHasher()`, calling `ph.verify(hash, password)` and `ph.check_needs_rehash(hash)`). Never use unmaintained `passlib` or raw SHA digests, adding `pwdlib[argon2]` only when migrating legacy bcrypt hashes alongside Argon2id.
- **Cloud Run and Cloud Tasks OIDC**: Prefer IAM service-to-service invoker auth (`roles/run.invoker`) or validate Google OIDC tokens via `google-auth` (`google.oauth2.id_token.verify_oauth2_token`), verifying `issuer == "https://accounts.google.com"`, `email_verified`, expected service account email, and exact service audience URL.
- **Bound JWKS fetches**: Cache provider JWKS with TLS verification and short TTL (`PyJWKClient(..., cache_keys=True, lifespan=300)`), failing `401` on network or key errors.

## Webhook Signature & Replay Defense

### 1. Read raw bytes before parsing JSON

- Verify the MAC over exact request `await request.body()`, never re-serialized dicts.

### 2. Run constant-time verification with a replay window

- Compute the expected HMAC-SHA256 digest, compare via `hmac.compare_digest(expected, provided)`, reject timestamps outside a bounded window (`abs(now - ts) <= 300`), and store delivery IDs when idempotency matters.

## Sessions, CSRF, & Security Headers

- **Cookies**: Store only opaque session IDs or HMAC-signed minimal claims, never PII or secrets in client cookies (`Secure` in production, `HttpOnly`, `SameSite=Lax`).
- **CSRF protection**: Use built-in CSRF and CSP in Django. In Litestar enable `CSRFConfig(secret=..., cookie_secure=config.environment == "production", cookie_httponly=True, cookie_samesite="lax")` and inject the token server-side (`{{ csrf_input | safe }}` for forms or `x-csrftoken` via `hx-headers` on `<body>` for non-form HTMX requests; set `cookie_httponly=False` only when client JS reads the cookie).
- **Default response headers**: Attach via pure ASGI middleware (avoid Litestar `after_request` closures per [litestar](litestar/GUIDE.md)):
  - `X-Content-Type-Options: nosniff`
  - `Referrer-Policy: strict-origin-when-cross-origin`
  - `X-Frame-Options: DENY`
  - `Permissions-Policy: camera=(), microphone=(), geolocation=()`
  - `Content-Security-Policy` for JSON APIs: `default-src 'none'; frame-ancestors 'none'; base-uri 'none'`
  - `Content-Security-Policy` for HTML/HTMX apps: `default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; object-src 'none'; frame-ancestors 'none'; base-uri 'self'` (add hashes or nonces instead of `'unsafe-inline'`)
  - `Strict-Transport-Security: max-age=31536000; includeSubDomains` when `environment == "production"` over HTTPS

## SSRF & Upload Boundaries

- **Outbound user-influenced URLs**: Enforce [ssrf-egress](../../code-security/references/code-review/references/ssrf-egress.md) (`https` only, no userinfo, `trust_env=False`, re-validate redirects, check resolved DNS including `ip.ipv4_mapped`, CGNAT, and NAT64, and pin the validated IP or route via an egress proxy).
- **Body caps and rate limits**: Enforce explicit request-body size limits (`FastAPI(max_body_size=...)` or Litestar `request_max_body_size`) before buffering payloads, and bound abusive callers with gateway rate limits or app rate-limit middleware (`429` plus `Retry-After`).
- **File uploads**: Enforce `max_upload_bytes` before buffering to disk, strip directory paths (`Path(filename).name`), generate server-owned storage keys, validate magic bytes plus extension allowlist, and serve downloads with `Content-Disposition: attachment` from a distinct origin or bucket when possible.

## Opt-In Policy Verification

Reserve formal policy proofs for finite, high-blast-radius authorization rules (multi-tenant RBAC/ABAC, IAM, or agent tool permissions), skipping them on routine CRUD checks.

- **In-process SMT checks (`z3-solver`)**: Add project-local `z3-solver` inside `pytest` to prove finite rule invariants such as no cross-tenant access path or no allow rule bypassing an explicit deny.
- **Externalized policy engines (Cedar)**: When policy rules evolve independently of app code, author ABAC rules in Cedar and run its built-in SMT analyzer in CI to catch overly permissive policies before deploy.

## Documentation

- [OWASP Cheat Sheets](https://cheatsheetseries.owasp.org/)
- [PyJWT docs](https://pyjwt.readthedocs.io/en/stable/)
- [argon2-cffi](https://argon2-cffi.readthedocs.io/)
- [Authlib](https://docs.authlib.org/en/latest/)
- [joserfc](https://jose.authlib.org/en/)
