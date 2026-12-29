---
name: engineering
description: "Cross-language engineering standards: craft, token efficiency, library floors, CLI/API contracts, observability, web security, testing, and benchmarking."
---

# Cross-Language Engineering Standards

Shared engineering contracts applied across Python, Go, and polyglot projects without repeating language-neutral rules in every stack skill.

## Routing

- **Load alongside stack skills**: Pair these guides with [python](../python/SKILL.md), [go](../go/SKILL.md), [web-frontend](../web-frontend/SKILL.md), [sql](../sql/SKILL.md), or [infra](../infra/SKILL.md).
- **Skip covered stack guides**: Skip an `engineering` guide when the active stack guide already covers that surface, unless setting a cross-language contract.
- **Pick only active boundaries**: Skip guides that do not match the task so agent context stays lean and focused.

## Task guides

<!-- guides:start -->

- [api-design](references/api-design.md): Design HTTP/RPC/SDK wire contracts: RFC 9457 errors, cursor pagination, idempotency, OpenAPI, SemVer, and client resilience.
- [cli-contracts](references/cli-contracts.md): Design language-agnostic CLI contracts: help, streams, exit codes, NO_COLOR/TTY, machine JSON, secrets, config precedence, and safety.
- [craft](references/craft.md): Apply readable, token-efficient code and docs, Tier A/B library adoption floors, flat domain structure, and library maintenance.
- [http-probing](references/http-probing.md): Probe HTTP with xh, run hurl smoke checks, query DNS with doggo.
- [observability](references/observability.md): Apply two-boundary error logging, Cloud Logging JSON fields, trace correlation, OTLP HTTP export, sampling, and cardinality bounds.
- [performance](references/performance.md): Benchmark CLIs and HTTP with hyperfine, oha, and Locust, and apply concurrency, parallelism, streaming, and low-allocation principles.
- [smoke](references/smoke.md): Smoke-test every repo task and CLI command, treating warnings as failures.
- [testing](references/testing.md): Apply red-green-refactor, frozen checkpoints, literal expectations, real collaborators, multi-seed stress, and the verification ladder.
- [web-security](references/web-security.md): Enforce OIDC/JWT verification, Argon2id, webhook HMAC replay defense, cookies, CSRF, security headers, SSRF, and upload bounds.

<!-- guides:end -->

## Documentation

### Stack skills

- [python](../python/SKILL.md)
- [go](../go/SKILL.md)
- [code-security](../code-security/SKILL.md)

### Workflow skills

- [docs](../docs/SKILL.md)
- [spec](../docs/references/spec/GUIDE.md)
- [mise](../mise/SKILL.md)
- [fmind-repositories](../fmind-repositories/SKILL.md)
- [subagent](../subagent/SKILL.md)
