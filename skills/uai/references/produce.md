---
name: produce
description: "Scaffold, design, harden, test, and package Go UAI adapters with github.com/fmind/uai and surfaces/uaitest."
---

# Produce UAI Adapters

Build a `<service>-uai` Go adapter once, keeping a 2-dependency pure Go SDK at the module root while projecting CLI, MCP, HTTP, Skill, Prompt, and Agent Plugin 1.1.0 surfaces from one static binary.

## Decide and scaffold

- **Skip native agent stacks**: Do not wrap ecosystems that already ship complete native agent tooling (Resend, Stripe, GitHub, Cloudflare).
- **Pick a template**: Use `minimal` for small single-package tools, `sdk` for reusable root Go SDK plus `internal/app` and `cmd/`, `local` for closed-world local tools (`OpenWorld: false`), and `portal` for `LocalOnly` private-JSON web portals.
- **Seed from OpenAPI**: Pass `--from-openapi <spec.json|yaml>` to generate typed operations from an existing OpenAPI 3.0 or 3.1 document.

```bash
go run github.com/fmind/uai/cmd/uai@latest init <tool> --template sdk --module github.com/<owner>/<tool>
go run github.com/fmind/uai/cmd/uai@latest init <tool> --template sdk --from-openapi openapi.yaml --module github.com/<owner>/<tool>
go run github.com/fmind/uai/cmd/uai@latest init <tool> --template local --module github.com/<owner>/<tool>
go run github.com/fmind/uai/cmd/uai@latest init <tool> --template portal --module github.com/<owner>/<tool>
cd <tool> && go mod tidy && go test ./...
```

## Keep pure SDK isolated

- **Root module boundary**: Keep `client.go` importing only stdlib plus `github.com/fmind/uai` (`httpclient`, `auth`, `secrets`, `logx`) with zero `init()`, zero `os.Exit`, and zero `surfaces/` imports.
- **App wiring and thin `main.go`**: Wire `uai.App`, operations, and embedded assets in `internal/app/`, keeping `cmd/<tool>/main.go` to one line calling `surfaces.Main(a)` or `surfaces.MainLocal(a, surfaces.WithAuthSurface(...))`.
- **Safe embeds**: Embed bundles via `//go:embed skills` and `//go:embed prompts` (never `all:`), rejecting dotfiles, symlinks, invisible Unicode, and plugin lifecycle hooks.

## Define typed operations and contracts

- **Register explicitly**: Use `uai.MustHandleRead`, `MustHandleWrite`, `MustHandleLocalRead`, or `MustHandleLocalWrite` (or error-returning `Handle*`) with typed `OpSpec[In, Out]` structs and `Annotations` (`ReadOnly`, `LocalReadOnly`, `Mutating`, `LocalMutating`).
- **Tag schemas cleanly**: Annotate input structs with `json`, `jsonschema`, and `uai` tags (`min`, `max`, `minlen`, `maxlen`, `pattern`, `default`, `example`).
- **Reserved root commands**: Avoid binding operations to `api`, `auth`, `completion`, `help`, `manifest`, `mcp`, `prompt`, `schema`, `skill`, or `version`.
- **Bound responses and writes**: Return `uai.Page[T]` for lists with `SupportsFields`, `KeepRequired`, and `MaxResponseBytes`, use `httpclient.Download` or `uai.WriteFileConfined` for `uai.DownloadReceipt` downloads, and provide `DryRun` handlers on mutating ops.
- **Use canonical errors**: Map failures to `UsageError`, `AuthError`, `ForbiddenError`, `NotFoundError`, `ConflictError`, `RateLimitedError`, `UpstreamError`, `TimeoutError`, `IOError`, or `RuntimeError` (set `ResponseMeta.StatusCode` for `201`, `202`, or `204`).
- **Extend without forking**: Attach cross-surface logic via `app.Use(opMW)`, `surfaces.WithHTTPMiddleware(mw)`, `surfaces.WithExtraSurfaces(s)`, or `httpapi.HTTPMount`.

## Harden egress, auth, and LocalOnly

- **SSRF-pinned egress**: Build outbound clients with `httpclient.New` or `httpclient.NewForOrigin` (`AllowedHosts`, `Proxy: nil`, TLS 1.2+, bounded redirects), never combining `AllowPublicHTTPS` with credentials, `Authenticator`, or `CookieJar`.
- **Credential separation**: Never put secrets in CLI flags or `Op` input structs, using `secrets.Resolver` for API keys, `auth.NewClientCredentialsSource` or `auth.OAuth2Provider` plus `auth.StartLoopbackCallback` for OAuth2, and `logx` for redaction.
- **Single-user web portals**: Set `app.LocalOnly = true`, pair `auth.SessionStore` (`0600` via `os.Root`) with `auth.NewSessionAuthenticator` and `surfaces.MainLocal`, and never embed headless browsers or DOM scrapers.
- **Self-hosted MCP and HTTP**: Pass explicit `--public-url`, `--jwks-url`, `--jwt-issuer`, and `--jwt-audience` on non-loopback `api agent` or `mcp http`, reserving `--allow-unauthenticated` strictly for read-only zero-secret public data.

## Generate manifests and verify

- **Check embedded bundles**: Run `<tool> skill check` and `<tool> prompt check` to verify budgets, links, and operation-ID alignment.
- **Generate deterministic manifests**: Run `<tool> manifest generate --dir .` (adding `--oci-image` or `--public-mcp-url` plus `--server-name` when publishing `server.json`) and gate zero drift with `<tool> manifest check --dir .`.
- **Enforce conformance tests**: Call `uaitest.VerifyPureSDKIsolation`, `VerifyCLI`, `VerifyMCPMatrix`, `VerifyAgentHTTP`, and `VerifyManifests` in `cmd/<tool>/main_test.go`, then run `cmd/uai check` in CI.

```bash
go run ./cmd/<tool> skill check
go run ./cmd/<tool> manifest generate --dir .
go run ./cmd/<tool> manifest check --dir .
go test -race -count=1 -cover ./...
go build -o /tmp/<tool> ./cmd/<tool> && go run github.com/fmind/uai/cmd/uai@latest check --bin /tmp/<tool> --dir .
```
