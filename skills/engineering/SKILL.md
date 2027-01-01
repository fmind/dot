---
name: engineering
description: "Cross-language standards: craft, debugging, ast-grep, CLI/API contracts, web security, probing (xh, hurl, doggo), benchmarking (hyperfine, oha), and port tracing (witr)."
---

# Cross-Language Engineering Standards

Shared engineering contracts and cross-language probing tools applied across Go, Python, and polyglot projects.

Keep language-neutral rules here instead of repeating them in every stack skill.

## Routing

- **Load alongside stack skills**: Pair these guides with [go](../go/SKILL.md), [python](../python/SKILL.md), [web-frontend](../web-frontend/SKILL.md), [sql](../sql/SKILL.md), or [infra](../infra/SKILL.md).
- **Pick only active boundaries**: Skip guides that do not match the task so agent context stays lean and focused.

## Task guides

<!-- guides:start -->

- [api-design](references/api-design.md): Design HTTP/RPC/SDK wire contracts: RFC 9457 errors, cursor pagination, idempotency, OpenAPI, SemVer, and client resilience.
- [cli-contracts](references/cli-contracts.md): Design language-agnostic CLI contracts: help, streams, exit codes, NO_COLOR/TTY, machine JSON, secrets, config precedence, and safety.
- [craft](references/craft.md): Apply readable code craft, ast-grep invariants, tool and Tier A/B library adoption floors, library maintenance, and proof ladder.
- [debugging](references/debugging.md): Run root-cause debugging across single and multi-component failures before patching, with a 3-strike architecture gate.
- [http-probing](references/http-probing.md): Probe HTTP/DNS with xh, hurl, and doggo, benchmark with hyperfine and oha, and trace ports/processes with witr.
- [web-security](references/web-security.md): Enforce OIDC/JWT verification, Argon2id, webhook HMAC replay defense, cookies, CSRF, security headers, SSRF, and upload bounds.

<!-- guides:end -->

## Documentation

- [go](../go/SKILL.md)
- [python](../python/SKILL.md)
- [code-security](../code-security/SKILL.md)
- [docs](../docs/SKILL.md)
- [mise](../mise/SKILL.md)
- [github/bootstrap](../github/references/bootstrap.md)
- [subagent](../subagent/SKILL.md)
