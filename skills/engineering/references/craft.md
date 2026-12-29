---
name: craft
description: "Apply readable, token-efficient code and docs, Tier A/B library adoption floors, flat domain structure, and library maintenance."
---

# Craft, Token Efficiency & Library Floors

Write simple, readable, fast code that humans and agents navigate cheaply.

Prefer stdlib over heavy or stale modules when `<= 50-80` tested lines suffice.

Adopt maintained libraries when parsers, crypto, protocols, or algorithms earn their keep.

## Structure and Readability

- **Flat domain structure**: Organize cohesive domain modules around `~500` LOC (`~750` LOC in Go) with small branch and argument counts, mirroring production modules cleanly in tests.
- **Modern idioms first**: Use current language and stdlib features on the pinned toolchain (such as Go `encoding/json/v2` and `go fix`) instead of legacy packages or compatibility shims.
- **Functional core, imperative shell**: Keep pure logic on immutable values in the core and push HTTP, SQL, env, filesystem, and clocks behind narrow consumer-side interfaces at real I/O boundaries.
- **Skip speculative layering**: Avoid empty `services/`, `repositories/`, `interfaces/`, and hidden DI containers until real consumers earn them.
- **Subtract before adding**: Fix root causes and delete dead branches or stale workarounds before layering new code that future agents will copy.
- **Disciplined public surface**: Export only intentional symbols and keep private plumbing minimal without hiding domain helpers behind unnecessary prefixes.

## Token-Efficient Code and Docs

- **One-line doc contracts**: Put a crisp one-line docstring or Godoc on every public module, type, and function, omitting obvious parameter and return boilerplate.
- **Expand only for invariants**: Add multi-line doc notes solely for non-obvious contracts, units, concurrency guarantees, or failure edge cases.
- **Why-only comments**: Explain non-obvious rationale in short plain sentences without semicolons, splitting onto separate lines when needed, and never narrate what the next line already says.
- **Direct errors and compact tests**: Return or raise errors directly without ceremonial wrappers, use compact table-driven tests, and delete dead wrappers and duplicated prose.

## Library Adoption Floor

Require every third-party dependency to clear its tier bar below unless justified in the manifest (`pyproject.toml` or `go.mod`). Reject heavy SDKs or stale wrappers when only 1 to 2 functions or endpoints are used.

| Criterion                | Tier A: Production Runtime                             | Tier B: Dev / Test Only                                        |
| :----------------------- | :----------------------------------------------------- | :------------------------------------------------------------- |
| **Maintenance**          | Release or commit `<= 12` mo                           | Active `<= 18` mo on current stack versions                    |
| **Bus factor**           | Multi-maintainer org with no `> 90%` solo prod risk    | Solo maintainer allowed if tiny and replaceable                |
| **Footprint**            | Minimal transitive deps and fast cold start            | Keep heavy CLIs and codegen out of runtime deps                |
| **License and security** | Permissive OSI license, clean vuln audit, 48h cooldown | Permissive OSI or unmodified MPL-2.0, clean audit and cooldown |

## Library Maintenance

- **Zero import or init side effects**: Importing a library must never read config, hit the network, create files, install signal handlers, or configure global loggers.
- **Zero process-wide I/O**: Never write to stdout, stderr, or process-wide default loggers inside reusable library packages.
- **Minimal runtime deps**: Prefer stdlib in libraries and isolate optional integrations behind extras or separate packages.
- **Zero test deps when easy**: Use stdlib assertions (`slices`/`maps`) in public libraries when they keep downstream graphs clean.
- **SemVer and clean retirements**: Evolve additively in minors and mark deprecations statically (`@warnings.deprecated` or `// Deprecated:`).
- **Release notes**: Publish release notes on GitHub Releases instead of duplicating a `CHANGELOG.md`.

## Documentation

- [python/craft](../../python/references/craft/GUIDE.md)
- [go/craft](../../go/references/craft/GUIDE.md)
- [python/library-maintenance](../../python/references/craft/library-maintenance.md)
- [No AI Slop: A Manifesto](https://gist.github.com/dexhorthy/4cc96f01be5b1208519e75dad250a948)
