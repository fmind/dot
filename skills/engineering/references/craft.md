---
name: craft
description: "Apply readable code craft, ast-grep invariants, tool and Tier A/B library adoption floors, library maintenance, and proof ladder."
---

# Craft, Adoption Floors & Proof Ladder

Write simple, fast code that humans and agents navigate cheaply, preferring stdlib when `<= 50-80` tested lines avoid a heavy dependency.

## Structure & adoption floors

- **Flat modules**: Target `~500` LOC per module (`~750` in Go) with small branch/argument counts, pure core logic on immutable values, narrow I/O boundaries, and one-line doc contracts on public symbols.
- **Deepen churn hotspots**: Before refactoring, scan `git log --oneline` to weight modules that change together often, collapse shallow pass-through wrappers into deep modules with narrow test surfaces (`one adapter = hypothetical seam, two = real`), and respect recorded ADRs ([adr-rfc](../../docs/references/adr-rfc.md)).
- **Scale tool bars by blast radius**: Check live ecosystems before writing `> ~150` LOC of custom glue, pilot on one repo first, and size requirements to exit cost:
  - **Local workstation UX**: User-space `mise` install, telemetry off, zero repo/client impact (solo/young tools allowed).
  - **Repo / CI CLI**: `linux-arm64`/`linux-x64`/`macos-arm64` binaries, checksums off `asdf` ([mise](../../mise/SKILL.md)), headless/agent-safe (`--non-interactive`, `--json`, isolated secrets), low exit cost, client-portable or optional.
  - **Runtime lib / Prod / SaaS**: Strict Tier A floor below plus license/ToS/GDPR review ([terms-review](../../code-security/references/terms-review.md)) and an exit plan.

### Library adoption floor

Reject heavy SDKs for 1 to 2 calls and apply proportional adoption hygiene before adding new dependencies:

| Criterion                | Tier A: Production Runtime                                 | Tier B: Dev / Test Only                                        |
| :----------------------- | :--------------------------------------------------------- | :------------------------------------------------------------- |
| **Maintenance**          | Actively maintained or intentionally stable/complete       | Maintained on current stack versions                           |
| **Bus factor**           | Healthy governance or low exit cost if small/replaceable   | Solo maintainer allowed if replaceable                         |
| **Footprint**            | Minimal transitive deps and fast cold start                | Keep heavy CLIs and codegen out of runtime deps                |
| **License and security** | Permissive OSI license, clean vuln audit, package cooldown | Permissive OSI or unmodified MPL-2.0, clean audit and cooldown |

## Library maintenance

- **Zero import or init side effects**: Never read config, hit the network, create files, install signal handlers, or configure global loggers on import or `init()`.
- **Zero process-wide I/O**: Never write to stdout, stderr, or process-wide default loggers inside reusable library packages.
- **Minimal deps & deprecations**: Prefer stdlib in libraries, keep SemVer changes additive, mark deprecations statically (`// Deprecated:` or `@warnings.deprecated`), and publish notes on GitHub Releases.

## Testing discipline & proof ladder

- **Real collaborators & determinism**: Prefer real parsers, temp dirs, embedded DBs, and local HTTP servers with literal expectations, shuffled runs, and barriers or virtual clocks (never wall-clock gates).
- **Always call `ast-grep`, never `sg`**: On Linux `/usr/bin/sg` is `newgrp`'s group launcher, so portable commands and scripts must invoke `ast-grep`.
- **Match modes**: Use `ast-grep run -p '<pattern>' -l <lang>` for ad-hoc queries, `ast-grep outline` for symbol maps, and `ast-grep scan` plus `ast-grep test` with `sgconfig.yml` for invariant gates.
- **Trust boundary & rewrites**: Keep `--custom-languages` at `ignore` on untrusted repos (native shared library load), and preview with `--json` before `-U`/`--update-all`.

```bash
ast-grep run -p '$A && $A' -l go --json .
ast-grep scan --config sgconfig.yml && ast-grep test --config sgconfig.yml
```

### Proof ladder

- Report only the exact verification scope you actually ran (local checks, CI, runtime, deploy, or release) and never imply a higher stage passed from a lower one.

Deep-module churn review ideas adapted from [mattpocock/skills](https://github.com/mattpocock/skills) (MIT), no text copied.
