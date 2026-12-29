---
name: craft
description: "Apply readable, token-efficient code and docs, Tier A/B library adoption floors, flat domain structure, and library maintenance."
---

# Craft, Token Efficiency & Library Floors

Write simple, fast code that humans and agents navigate cheaply.

Prefer stdlib when `<= 50-80` tested lines suffice, adopting maintained libraries when parsers, crypto, protocols, or algorithms earn their keep.

## Structure and Readability

- **Flat domain structure**: Target `~500` LOC per module (`~750` in Go) with small branch and argument counts, mirroring production files cleanly in tests.
- **Modern idioms first**: Use current language and stdlib features on the pinned toolchain instead of legacy packages or compatibility shims.
- **Functional core, imperative shell**: Keep pure logic on immutable values and push HTTP, SQL, env, filesystem, and clocks behind narrow I/O interfaces.
- **Skip speculative layering**: Avoid empty `services/`, `repositories/`, `interfaces/`, and hidden DI containers until real consumers earn them.
- **Subtract before adding**: Fix root causes and delete dead branches or workarounds before layering new code that future agents will copy.

## Token-Efficient Code and Docs

Follow crisp prose rules (see [No AI Slop](https://gist.github.com/dexhorthy/4cc96f01be5b1208519e75dad250a948)).

- **One-line doc contracts**: Put a single-line docstring or Godoc on public symbols, expanding only for non-obvious invariants, units, concurrency, or edge cases.
- **Why-only comments**: Explain non-obvious rationale in short plain sentences without semicolons, and never narrate what the next line already says.
- **Direct errors and compact tests**: Return or raise errors directly without ceremonial wrappers, using compact table-driven tests.

## Library Adoption Floor

Require every third-party dependency to clear its tier bar below unless justified in the manifest (`pyproject.toml` or `go.mod`). Reject heavy SDKs for 1 to 2 calls.

| Criterion                | Tier A: Production Runtime                             | Tier B: Dev / Test Only                                        |
| :----------------------- | :----------------------------------------------------- | :------------------------------------------------------------- |
| **Maintenance**          | Release or commit `<= 12` mo                           | Active `<= 18` mo on current stack versions                    |
| **Bus factor**           | Multi-maintainer org with no `> 90%` solo prod risk    | Solo maintainer allowed if tiny and replaceable                |
| **Footprint**            | Minimal transitive deps and fast cold start            | Keep heavy CLIs and codegen out of runtime deps                |
| **License and security** | Permissive OSI license, clean vuln audit, 48h cooldown | Permissive OSI or unmodified MPL-2.0, clean audit and cooldown |

## Library Maintenance

- **Zero import or init side effects**: Never read config, hit the network, create files, install signal handlers, or configure global loggers on import or `init()`.
- **Zero process-wide I/O**: Never write to stdout, stderr, or process-wide default loggers inside reusable library packages.
- **Minimal deps**: Prefer stdlib in libraries, isolate optional extras, and use stdlib assertions to keep downstream graphs clean.
- **SemVer and releases**: Evolve additively in minors, mark deprecations statically (`@warnings.deprecated` or `// Deprecated:`), and publish notes on GitHub Releases.
