---
name: security-and-auth
description: "Harden Go services with CrossOriginProtection, os.Root, crypto/mldsa, Argon2id, go-oidc, JWT v5, HMAC, and govulncheck."
---

# Go Security & Authentication

Defend trust boundaries with standard Go primitives first and well-audited packages for OIDC, JWT, and password hashing.

Shared auth, webhook, cookie, header, SSRF, and upload rules live in [engineering/web-security](../../engineering/references/web-security.md).

## Defaults

### Platform and filesystem defenses

- **CSRF (`net/http.CrossOriginProtection`)**: Wrap browser-facing state-changing handlers to reject cross-origin non-safe requests via `Sec-Fetch-Site` and `Origin`/`Host` checks.
- **Path confinement (`os.Root`)**: Read or write workspace-relative paths strictly through `os.OpenRoot(base)` to block traversal and symlink escapes.
- **Post-quantum signatures (`crypto/mldsa`)**: Use stdlib FIPS 204 ML-DSA when designing long-lived signature systems (verify FIPS 140-3 module requirements).

### HTTP headers, uploads, and egress

- **Security headers**: Set the baseline response headers and strict CSP/HSTS defined in [engineering/web-security](../../engineering/references/web-security.md) for production traffic.
- **Upload handling**: Cap bodies with `http.MaxBytesReader`, sanitize names with `filepath.Base`, inspect content via `http.DetectContentType`, and confine writes with `os.Root`.
- **SSRF IP pinning**: Pin validated IPs inside `http.Transport.DialContext` via `net/netip` and `Unmap()` against private, CGNAT, and NAT64 ranges, re-validating redirects in `CheckRedirect`.

### Identity, tokens, and secrets

- **OIDC and OAuth2**: Verify ID tokens and JWKS discovery with `github.com/coreos/go-oidc/v3` (never skipping `iss`, `aud`, or `exp`), or validate Cloud Run/Tasks tokens via `google.golang.org/api/idtoken.Validate`.
- **JWT (`github.com/golang-jwt/jwt/v5`)**: Pin allowed algorithms with `jwt.WithValidMethods([]string{"RS256"})` (or `EdDSA`) and validate issuer, audience, and clock skew.
- **Passwords (`golang.org/x/crypto/argon2`)**: Hash with Argon2id, random `crypto/rand` salt, and compare with `crypto/subtle.ConstantTimeCompare`.
- **Webhooks**: Verify HMAC-SHA256 signatures over raw bounded bytes with `hmac.Equal` and enforce a tight timestamp replay window.
- **YAML hardening (`go.yaml.in/yaml/v4`)**: Pair `yaml.NewLoader` with `plugin/loaderlimits` and `plugin/aliasdata` (`WithDisable(true)`) for parse-time depth and alias bounds.
- **YAML node validation**: Validate the decoded `yaml.Node` for multi-document streams, duplicate mapping keys (`WithUniqueKeys` skips `*yaml.Node`), and total node count before binding structs.

### Continuous scanning

- **Static linting**: Keep `gosec` enabled in `.golangci.yml` with exclusions scoped to `_test.go` only.
- **Dependency and secret scans**: Run `govulncheck` via `tools/govulncheck.mod` (`mise run vuln`, `-format sarif` in CI) and betterleaks ([code-security](../../code-security/SKILL.md)).
- **Capability audit**: Pin [Google Capslock](https://github.com/google/capslock) in `tools/capslock.mod` (`mise run caps`) to audit transitive dependency capabilities (network, filesystem, `unsafe`).
- **Capability diff on upgrades**: Record JSON baselines with `-output=json` and compare via `-output=compare <baseline.json>`.
- **Git diff check**: Run `go run github.com/google/capslock/cmd/capslock-git-diff@<ver> main .` before merging Go dependency bumps.

## Documentation

- [Go security docs](https://go.dev/doc/security/)
- [govulncheck](https://go.dev/doc/security/vuln/)
- [go-oidc v3](https://pkg.go.dev/github.com/coreos/go-oidc/v3/oidc)
- [golang-jwt v5](https://pkg.go.dev/github.com/golang-jwt/jwt/v5)
