---
name: craft
description: "Apply readable code craft, ast-grep invariants, Tier A/B library floors, library maintenance, and proof ladder."
---

# Craft, Library Floors & Proof Ladder

Write simple, fast code that humans and agents navigate cheaply.

Prefer stdlib when `<= 50-80` tested lines suffice, adopting maintained libraries when parsers, crypto, protocols, or algorithms earn their keep.

## Structure and Readability

- **Flat domain structure**: Target `~500` LOC per module (`~750` in Go) with small branch and argument counts, mirroring production files cleanly in tests.
- **Functional core, imperative shell**: Keep pure logic on immutable values and push HTTP, SQL, env, filesystem, and clocks behind narrow I/O interfaces.
- **Skip speculative layering**: Avoid empty `services/`, `repositories/`, `interfaces/`, and hidden DI containers until real consumers earn them.
- **One-line doc contracts**: Document public symbols in one line, expanding only for invariants or edge cases.
- **Why-only comments**: Explain non-obvious rationale without narrating code.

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
