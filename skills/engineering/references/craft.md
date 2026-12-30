---
name: craft
description: "Apply readable code craft, ast-grep invariants, tool and Tier A/B library adoption floors, library maintenance, and proof ladder."
---

# Craft, Adoption Floors & Proof Ladder

Write simple, fast code that humans and agents navigate cheaply.

Prefer stdlib when `<= 50-80` tested lines suffice, adopting maintained libraries when parsers, crypto, protocols, or algorithms earn their keep.

## Structure and Readability

- **Flat domain structure**: Target `~500` LOC per module (`~750` in Go) with small branch and argument counts, mirroring production files cleanly in tests.
- **Functional core, imperative shell**: Keep pure logic on immutable values and push HTTP, SQL, env, filesystem, and clocks behind narrow I/O interfaces.
- **Small core, demand-driven surface**: Keep the core small, orthogonal, and composable, and skip speculative micro-features, flags, or layers until a real consumer (user or downstream caller) needs them.
- **One-line doc contracts**: Document public symbols in one line, expanding only for invariants or edge cases.
- **Why-only comments**: Explain non-obvious rationale without narrating code.

## Tool & Software Adoption

- **Live scan before custom glue**: Before writing a new internal tool (`> ~150` LOC or a new config/storage format) or adding a second major feature to custom glue, check live standard CLIs and adjacent trusted ecosystems (already-adopted publishers, tool registries, and official CLIs) instead of relying on model memory.
- **Adopt to subtract and pilot first**: Require every new tool to retire custom code, replace a heavier tool, or fix a recurring pain, proving it on one repository before generalizing.
- **Scale the bar by blast radius and exit cost**: Size maturity and bus-factor requirements to lock-in and audience rather than applying runtime library rules to replaceable CLIs.

| Scope                         | Examples                                       | Adoption bar                                                                                                                                                                                                                                        | Young or solo tool allowed?                                                  |
| :---------------------------- | :--------------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :--------------------------------------------------------------------------- |
| **Local workstation UX**      | Shells, multiplexers, local helpers            | User-space `mise` install, telemetry off, zero repo or client impact                                                                                                                                                                                | Yes (minutes to revert)                                                      |
| **Repo / CI CLI**             | Formatters, scanners, secret runners, IaC CLIs | `linux-arm64`/`linux-x64`/`macos-arm64` binaries, checksums off `asdf` ([tool-versions](../../mise/references/tool-versions.md)), headless/agent-safe (`--non-interactive`, `--json`, isolated secrets), low exit cost, client-portable or optional | Yes when config is plain/standard and exit cost is low, after a 1-repo pilot |
| **Runtime lib / Prod / SaaS** | App deps, DBs, external services               | Strict Tier A floor below plus license, ToS, and GDPR review ([terms-review](../../code-security/references/terms-review.md)) and an explicit exit plan                                                                                             | No unless justified                                                          |

## Library Adoption Floor

Require every third-party dependency to clear its tier bar below unless justified in the manifest (`go.mod` or `pyproject.toml`). Reject heavy SDKs for 1 to 2 calls.

| Criterion                | Tier A: Production Runtime                             | Tier B: Dev / Test Only                                        |
| :----------------------- | :----------------------------------------------------- | :------------------------------------------------------------- |
| **Maintenance**          | Release or commit `<= 12` mo                           | Active `<= 18` mo on current stack versions                    |
| **Bus factor**           | Multi-maintainer org with no `> 90%` solo prod risk    | Solo maintainer allowed if tiny and replaceable                |
| **Footprint**            | Minimal transitive deps and fast cold start            | Keep heavy CLIs and codegen out of runtime deps                |
| **License and security** | Permissive OSI license, clean vuln audit, 48h cooldown | Permissive OSI or unmodified MPL-2.0, clean audit and cooldown |

## Library Maintenance

- **Zero import or init side effects**: Never read config, hit the network, create files, install signal handlers, or configure global loggers on import or `init()`.
- **Zero process-wide I/O**: Never write to stdout, stderr, or process-wide default loggers inside reusable library packages.
- **Minimal deps**: Prefer stdlib in libraries and keep SemVer changes additive.
- **Deprecations and releases**: Mark deprecations statically (`// Deprecated:` or `@warnings.deprecated`) and publish notes on GitHub Releases.

## Testing Discipline & Proof Ladder

- **Real collaborators and literal expectations**: Prefer real parsers, temp dirs, embedded DBs, and local HTTP servers with hand-checked literals and shuffled runs.
- **No wall-clock gates**: Synchronize concurrency with barriers or virtual clocks and prove complexity with counters or benchmarks.

### Structural search and invariants (`ast-grep`)

- **Always call `ast-grep`, never `sg`**: On Linux `/usr/bin/sg` is `newgrp`'s group launcher, so portable commands and scripts must invoke `ast-grep`.
- **Match mode to task**: Use `ast-grep run -p '<pattern>' -l <lang>` for ad-hoc AST queries, `ast-grep outline` for symbol maps, and `ast-grep scan` plus `ast-grep test` with `sgconfig.yml` for repo invariant gates.
- **Hold the custom-language boundary**: Keep `--custom-languages` at its default `ignore` on untrusted repos because `allow` or `trust` loads native shared libraries.
- **Preview before rewriting**: Inspect matches with `--json` before passing `-U`/`--update-all`.

```bash
ast-grep run -p '$A && $A' -l go --json .
ast-grep scan --config sgconfig.yml && ast-grep test --config sgconfig.yml
```

### Proof ladder

- Claim only the highest proven rung with artifact ID, environment, command, and timestamp.
- Rungs: `source-ready` -> `local-green` -> `exact-head-CI` -> `runtime-proven` -> `deployed` -> `release-published`.
