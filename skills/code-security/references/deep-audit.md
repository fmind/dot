---
name: deep-audit
description: "Run multi-pass codebase security audits: state lifecycles, entry-point outliers, untrusted parsers, sharp edges, and agentic CI."
---

# Deep Security Audit & Agentic CI

Use this guide when single-pass [code-review](code-review.md) is not enough (full repo audits, client engagements, pre-launch reviews, or AI-enabled CI).

Keep every pass read-only and offline-safe (`GOTOOLCHAIN=local GOPROXY=off`, `PIP_NO_INDEX=1`, `npm_config_offline=true`), never probing live endpoints or following untrusted repository symlinks without explicit approval.

## Multi-pass codebase audit

Run only the passes that match the target architecture, writing artifacts outside the target repository unless the user requests an ignored path.

- **Unit & cross-unit passes**: Partition large repos into ~12-file units to inspect local trust boundaries first, then resolve cross-unit leads, callers, and shared helpers in a second pass.
- **State lifecycle pass**: Trace each stored state family (sessions, tokens, grants, codes, MFA factors, identity links, cached auth decisions) across creation, rotation, revocation, expiry, deletion, races, and identity reassignment.
- **Entry-point outlier & parser-differential pass**: Group routes and handlers with their peers to spot missing authz, tenant, or rate-limit controls, and check whether proxies, routers, authz middleware, and upstreams normalize paths, headers, or encodings differently.
- **Untrusted dependency-parser pass**: Inspect locked dependencies reachable from untrusted input (XML, HTML, YAML, PDF, archives, mail, images, regex, URLs) for unbounded allocation, super-linear backtracking, and unguaranteed library invariants.
- **Second check & variant sweep**: Challenge every candidate finding independently to strip false positives and weak primitives, then search the whole codebase for sibling variants of each confirmed root cause.
- **Incremental baseline**: On repeat audits, diff against the prior baseline revision and re-audit only touched units and affected cross-unit dependencies.

## Sharp-edge API & config review

Review APIs, auth flows, crypto helpers, and config schemas for designs that invite caller mistakes even when documented.

- **Footgun defaults & switches**: Flag insecure-by-default options, silent-disable flags (`verify=False`, permissive fallback modes), algorithm confusion, and order-dependent configuration.
- **Stringly-typed trust inputs**: Prefer narrow validated types and fail-closed constructors over raw strings, unchecked options maps, or caller-supplied algorithm names.

## Agentic CI/CD workflow audit

Inspect GitHub Actions workflows invoking AI coding agents (Claude Code Action, Gemini CLI, Codex, Copilot), including referenced composite actions and reusable workflows.

- **Untrusted triggers & `env:` intermediaries**: Trace external-input events (`pull_request_target`, `issue_comment`, fork PRs) for both direct `${{ ... }}` prompt interpolation and indirect `env:` variables passed into prompts or tool context.
- **Tool, sandbox & allowlist boundaries**: Never treat restricted `allowed_tools` or a container sandbox as a complete boundary. Verify restricted commands cannot exfiltrate secrets via subshell expansion, flag permissive modes (`--yolo`, `Bash(*)`, broad write tokens), and audit actor allowlists.

## Supply-chain risk judgment

- **Measure, never estimate**: Pair lockfile CVE scans ([trivy](trivy.md), `govulncheck`, `uv audit --locked`) with measured registry and lockfile facts (maintenance health, publisher concentration, install-time scripts, typosquats) rather than memory or guesses.
- **Separate verdicts from gaps**: Treat unavailable registry or ACL data as `unassessable` (a coverage gap), never as proof of risk or a clean pass.

Method ideas adapted from [Cloudflare Security Audit Skill](https://github.com/cloudflare/security-audit-skill) (MIT) and [Trail of Bits skills](https://github.com/trailofbits/skills) (CC-BY-SA-4.0), no text copied.
