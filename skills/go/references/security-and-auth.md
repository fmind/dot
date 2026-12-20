---
name: security-and-auth
description: "Harden Go services with CrossOriginProtection, os.Root, crypto/mldsa, Argon2id, go-oidc, JWT v5, HMAC, and govulncheck."
---

# Go Security & Authentication

Defend trust boundaries with standard Go 1.27+ primitives first and well-audited packages for OIDC, JWT, and password hashing.

Shared auth, webhook, cookie, header, SSRF, and upload rules live in [engineering/web-security](../../engineering/references/web-security.md).

## Defaults

### Platform and filesystem defenses

- **CSRF (`net/http.CrossOriginProtection`)**: Wrap browser-facing state-changing handlers to reject cross-origin non-safe requests via `Sec-Fetch-Site` and `Origin`/`Host` checks without fragile static tokens.
- **Path confinement (`os.Root`)**: Read or write workspace-relative paths strictly through `os.OpenRoot(base)` to block traversal and symlink escapes.
- **Post-quantum signatures (`crypto/mldsa`)**: Use Go 1.27's FIPS 204 ML-DSA package when designing long-lived signature systems (note FIPS 140-3 module version requirements).
- **Security headers and uploads**: Set `X-Content-Type-Options: nosniff`, `Referrer-Policy: strict-origin-when-cross-origin`, `X-Frame-Options: DENY`, `Permissions-Policy`, strict CSP, and HSTS in prod, capping bodies with `http.MaxBytesReader`, sanitizing names with `filepath.Base`, checking `http.DetectContentType`, and confining writes with `os.Root`.
- **SSRF IP pinning**: Pin validated IPs inside a custom `http.Transport.DialContext` using `net/netip` and `Unmap()` to block private, CGNAT, and NAT64 ranges, and re-validate redirects inside `CheckRedirect`.

### Identity, tokens, and secrets

- **OIDC and OAuth2**: Verify ID tokens and JWKS discovery with `github.com/coreos/go-oidc/v3` (never skip signature, `iss`, `aud`, or `exp` checks), or validate Cloud Run and Cloud Tasks tokens with `google.golang.org/api/idtoken.Validate`.
- **JWT (`github.com/golang-jwt/jwt/v5`)**: Pin allowed algorithms explicitly via `jwt.WithValidMethods([]string{"RS256"})` (or `EdDSA`) and validate issuer, audience, and clock skew.
- **Passwords (`golang.org/x/crypto/argon2`)**: Hash with Argon2id, random per-user `crypto/rand` salt, and compare derived bytes using `crypto/subtle.ConstantTimeCompare`.
- **Webhooks**: Verify HMAC-SHA256 signatures over raw bounded request bytes with `hmac.Equal` and enforce a tight timestamp replay window.

### Continuous scanning

- **Static and dependency gates**: Keep `gosec` enabled in `.golangci.yml` (excluding `_test.go` only), scan dependencies with `govulncheck` (`mise run check:vuln`, `-format sarif` for CI), and scan secrets with `betterleaks` ([code-security](../../code-security/SKILL.md)).

## Documentation

- [Go security docs](https://go.dev/doc/security/)
- [govulncheck](https://go.dev/doc/security/vuln/)
- [go-oidc v3](https://pkg.go.dev/github.com/coreos/go-oidc/v3/oidc)
- [golang-jwt v5](https://pkg.go.dev/github.com/golang-jwt/jwt/v5)
- Companion guides: [engineering/web-security](../../engineering/references/web-security.md), [engineering/api-design](../../engineering/references/api-design.md), [code-security](../../code-security/SKILL.md), [http-api](http-api/GUIDE.md).
