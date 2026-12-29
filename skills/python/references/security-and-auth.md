---
name: security-and-auth
description: "Implement OIDC/OAuth2, JWT, Argon2id, webhook HMAC, CSRF, and HTTP security headers."
---

# Web Security, Auth, & Boundaries

Python library picks and wiring for fail-closed HTTP services. Shared contracts live in [engineering/web-security](../../engineering/references/web-security.md), and [code-review](../../code-security/references/code-review.md) owns audits.

## Auth, JWT & Passwords

- **`PyJWT[crypto]`**: Pin `algorithms=["RS256", "ES256"]` and verify signature, `exp` with bounded `leeway`, `iss`, and `aud`.
- Cache JWKS with `PyJWKClient(..., cache_keys=True, lifespan=300)` over TLS, failing `401` on errors.
- **One JWT library**: Never install both `PyJWT` and `joserfc`. Use `joserfc` alone when `authlib` is already present.
- **OAuth2 / OIDC and JWE**: Use `authlib` (patched via `uv audit`) for auth-code plus PKCE, discovery, and JWE, keeping verifiers and nonces in server sessions.
- **Authlib typing**: Declare `joserfc` if imported and use `authlib.integrations.httpx_client` for `httpx2`.
- Add `types-Authlib[httpx2]` or narrow wrappers since `authlib` lacks `py.typed`.
- **Google OIDC**: Prefer IAM `roles/run.invoker`, or validate via `google.oauth2.id_token.verify_oauth2_token`.
- Check `https://accounts.google.com`, `email_verified`, service account email, and audience URL.
- **Password hashing**: Use `argon2-cffi` (`argon2.PasswordHasher()`, `verify`, `check_needs_rehash`).
- Never use `passlib` or raw SHA digests, and add `pwdlib[argon2]` only for legacy bcrypt migrations.

## Webhooks, Headers, SSRF & Policy Proofs

- **Webhooks**: Compute HMAC-SHA256 over exact `await request.body()` (never re-serialized dicts) and compare via `hmac.compare_digest`.
- Reject `abs(now - ts) > 300` and persist delivery IDs for idempotency.
- **Cookies, CSRF, and headers**: Follow [engineering/web-security](../../engineering/references/web-security.md#cookies-csrf-and-security-headers) for opaque cookies, CSRF, CSP, and HSTS attached via pure ASGI middleware.
- **SSRF and uploads**: Enforce [web-security](../../engineering/references/web-security.md#ssrf-egress) (`trust_env=False`, DNS checks for `ip.ipv4_mapped`, CGNAT, NAT64, IP pinning).
- Set `FastAPI(max_body_size=...)` and strip upload paths via `Path(filename).name`.
- **Opt-in policy proofs**: Prove finite high-blast-radius RBAC/ABAC or IAM invariants via `z3-solver` inside pytest or run Cedar's SMT analyzer in CI.
