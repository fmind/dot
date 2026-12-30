---
name: go
description: "Go libraries, CLIs, ServeMux/Huma APIs, GOTH UIs, workers/jobs, SQL, testing, releases: golangci-lint, GoReleaser."
---

# Go Engineering

Build lean, static Go libraries, CLIs, HTTP APIs, GOTH web UIs, workers/jobs, MCP servers, and ADK agents using stdlib first (`CGO_ENABLED=0`) and proven packages.

## Routing

- **Routine work**: Skip loading guides for small bugfixes or plain stdlib edits while honoring the core defaults below.
- **New services or strict contracts**: Load only the needed guides (`foundation`, `craft`, `testing`, plus the matching domain guide).
- **Modern stdlib**: Prefer `encoding/json/v2`, stdlib `uuid`, `math/rand/v2`, `new(expr)`, `iter.Seq`, `os.Root`, and `go fix` per [craft](references/craft/GUIDE.md).
- **Typed decoding**: Prefer typed structs (`jsontext.Value`, `yaml.Node`) over `map[K]any`, `[]any`, `any`, and `reflect` on known schemas.

## Task guides

<!-- guides:start -->

- [cli](references/cli.md): Build Go CLIs and entrypoints with urfave/cli/v3, env sources, exits, and JSON output.
- [craft](references/craft/GUIDE.md): Go craft, modern stdlib (json/v2, uuid, os.Root, go fix), concurrency lifecycle, and library floor.
- [database-and-jobs](references/database-and-jobs.md): Configure Go SQL, migrations, and background workers/jobs: pgx/v5, sqlc, sqlite, goose/v3, river, Cloud Tasks.
- [foundation](references/foundation/GUIDE.md): Configure Go module layout, Lean/Standard mise tasks, golangci-lint, Lefthook, govulncheck, and bootstrap.
- [http-api](references/http-api.md): Build Go HTTP APIs and clients with ServeMux, opt-in huma/v2, auth/security, slog/OTel, and graceful drain.
- [release](references/release.md): Release Go binaries and modules with GoReleaser, checksums, actions/attest, and SemVer tags.
- [testing](references/testing.md): Write Go tests and benchmarks with testing stdlib, go-cmp, -race, synctest, fuzzing, benchstat, and pprof.
- [web-ui](references/web-ui.md): Build server-rendered Go web UIs with GOTH (templ, vendored HTMX, standalone Tailwind, embed.FS).

<!-- guides:end -->

## Documentation

- [engineering](../engineering/SKILL.md)
- [python](../python/SKILL.md)
- [agent-frameworks](../agent-frameworks/SKILL.md)
- [infra/containerize](../infra/references/containerize.md)
- [gcloud/cloud-run](../gcloud/references/cloud-run/GUIDE.md)
- [github/ci-cd](../github/references/ci-cd/GUIDE.md)
- [mise](../mise/SKILL.md)
- [fmind-repositories](../fmind-repositories/SKILL.md)
