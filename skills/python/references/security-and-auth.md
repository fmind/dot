---
name: security-and-auth
description: "Implement OIDC/OAuth2, JWT, Argon2id, webhook HMAC, CSRF, and HTTP security headers."
---

# Web Security, Auth, & Boundaries

Python library picks and wiring for fail-closed HTTP services and browser apps.

Shared contracts live in [engineering/web-security](../../engineering/references/web-security.md), while [code-review](../../code-security/references/code-review/GUIDE.md) owns audits.

## OIDC, OAuth2 Login, & Password Hashing

### JWT and JWKS verification

- **`PyJWT[crypto]`**: Pin explicit `algorithms=["RS256", "ES256"]` and verify signature, `exp` with bounded `leeway`, `iss`, and `aud` per [engineering/web-security](../../engineering/references/web-security.md#auth-oidc-and-passwords).
- **One JWT library**: Never install both `PyJWT` and `joserfc`, using `joserfc` alone when `authlib` is already present.
- **JWKS cache**: Use `PyJWKClient(..., cache_keys=True, lifespan=300)` over TLS, failing `401` on errors.

### OAuth2, OIDC, and Cloud Run

- **OAuth2 / OIDC and JWE**: Use `authlib` (patched against known advisories via `uv audit`) for auth-code plus PKCE, discovery, and JWE, keeping verifiers and nonces in server sessions.
- **Authlib typing**: Declare `joserfc` if imported, use `authlib.integrations.httpx_client` for `httpx2`, and add `types-Authlib[httpx2]` or narrow wrappers since `authlib` lacks `py.typed`.
- **Google OIDC**: Prefer IAM `roles/run.invoker`, or validate via `google.oauth2.id_token.verify_oauth2_token` checking `https://accounts.google.com`, `email_verified`, service account email, and audience URL.

### Password hashing

- **`argon2-cffi`**: Hash with `ph = argon2.PasswordHasher()`, calling `ph.verify` and `ph.check_needs_rehash`.
- **Legacy migration**: Never use `passlib` or raw SHA digests, adding `pwdlib[argon2]` only for legacy bcrypt migrations.

## Webhook Signature & Replay Defense

### 1. Read raw bytes before parsing JSON

- Compute HMAC-SHA256 over exact `await request.body()`, never re-serialized dicts.

### 2. Compare in constant time with a replay window

- Verify via `hmac.compare_digest(expected, provided)`, reject `abs(now - ts) > 300`, and persist delivery IDs for idempotency.

## Sessions, CSRF, & Security Headers

### Cookies and CSRF wiring

- **Cookies**: Follow [engineering/web-security](../../engineering/references/web-security.md#cookies-csrf-and-security-headers) for opaque cookies (`Secure`, `HttpOnly`, `SameSite=Lax`).
- **Django**: Use built-in CSRF and CSP middleware.
- **Litestar `CSRFConfig`**: Set `cookie_secure=config.environment == "production"`, `cookie_httponly=True`, and `cookie_samesite="lax"`.
- **Litestar forms and HTMX**: Render `{{ csrf_input | safe }}` or `x-csrftoken` via `hx-headers` on `<body>`, setting `cookie_httponly=False` only when client JS reads the cookie.

### Response headers

- **ASGI middleware**: Attach headers, CSP, and HSTS from [engineering/web-security](../../engineering/references/web-security.md#cookies-csrf-and-security-headers) via pure ASGI middleware, avoiding Litestar `after_request` closures per [litestar](litestar.md).

## SSRF & Upload Boundaries

- **Outbound URLs**: Enforce [ssrf-egress](../../code-security/references/code-review/references/ssrf-egress.md) with `trust_env=False`, DNS checks covering `ip.ipv4_mapped`, CGNAT, and NAT64, and IP pinning or egress proxy.
- **Body caps and uploads**: Set `FastAPI(max_body_size=...)` or Litestar `request_max_body_size`, strip paths via `Path(filename).name`, and follow [engineering/web-security](../../engineering/references/web-security.md#ssrf-limits-and-uploads).

## Opt-In Policy Verification

Reserve formal proofs for finite, high-blast-radius authorization rules such as multi-tenant RBAC/ABAC, IAM, or agent tool permissions.

- **In-process SMT (`z3-solver`)**: Prove finite invariants inside pytest such as zero cross-tenant access or deny precedence.
- **Externalized policy (Cedar)**: Run Cedar's SMT analyzer in CI on evolving ABAC rules before deploy.

## Documentation

- [engineering/web-security](../../engineering/references/web-security.md)
- [OWASP Cheat Sheets](https://cheatsheetseries.owasp.org/)
- [PyJWT docs](https://pyjwt.readthedocs.io/en/stable/)
- [argon2-cffi](https://argon2-cffi.readthedocs.io/)
- [Authlib](https://docs.authlib.org/en/latest/)
- [joserfc](https://jose.authlib.org/en/)
