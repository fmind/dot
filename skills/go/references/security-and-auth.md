---
name: security-and-auth
description: "Harden Go services with CrossOriginProtection, os.Root, crypto/mldsa, Argon2id, go-oidc, JWT v5, HMAC, and govulncheck."
---

# Go Security & Authentication

Defend trust boundaries with standard Go primitives first and well-audited packages for OIDC, JWT, and password hashing.

Shared auth, webhook, cookie, header, SSRF, and upload rules live in [engineering/web-security](../../engineering/references/web-security.md).

## Defaults

### Platform, uploads, and egress

- **CSRF (`CrossOriginProtection`)**: Wrap cookie-authenticated mutations to reject cross-origin requests via `Sec-Fetch-Site` and `Origin`/`Host`.
- **Path confinement (`os.Root`)**: Confine workspace-relative reads and writes per [craft](craft/GUIDE.md#modern-stdlib-and-safe-io) to block traversal and symlink escapes.
- **Post-quantum signatures (`crypto/mldsa`)**: Use stdlib FIPS 204 ML-DSA for long-lived signatures (confirm FIPS 140-3 module requirements).
- **Uploads and SSRF**: Cap uploads with `http.MaxBytesReader` + `filepath.Base` + `http.DetectContentType` inside `os.Root`, and pin egress IPs per [http-api](http-api/GUIDE.md#hardened-outbound-clients).

### Identity, tokens, and YAML

- **OIDC and OAuth2**: Verify tokens via `coreos/go-oidc/v3` (check `iss`, `aud`, `exp`) or Cloud Run/Tasks tokens via `google.golang.org/api/idtoken.Validate`.
- **JWT (`golang-jwt/jwt/v5`)**: Pin allowed algorithms with `jwt.WithValidMethods([]string{"RS256"})` (or `EdDSA`) and validate issuer, audience, and leeway.
- **Passwords**: Hash with `x/crypto/argon2` (Argon2id + `crypto/rand` salt) and compare via `crypto/subtle.ConstantTimeCompare`.
- **Webhooks**: Verify raw-byte HMAC-SHA256 digests with `hmac.Equal` and enforce a tight timestamp replay window.
- **YAML parse limits (`go.yaml.in/yaml/v4`)**: Pair `yaml.NewLoader` with `plugin/loaderlimits` and `plugin/aliasdata` (`WithDisable(true)`) for depth and alias bounds.
- **YAML duplicate keys**: Validate decoded `*yaml.Node` trees for multi-doc streams, node count, and duplicate keys (`WithUniqueKeys` only runs on struct decode).

### Continuous scanning

- **Static and vuln scans**: Keep `gosec` enabled in `.golangci.yml` (`_test.go` exclusions only) and run `govulncheck` via `tools/govulncheck.mod` (`mise run vuln`).
- **Ad-hoc capability vetting**: Check new third-party deps on [deps.dev](https://deps.dev) or run [Capslock](https://github.com/google/capslock) (`capslock-git-diff@<ver>`) on demand.
