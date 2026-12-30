---
name: fmind-repositories
description: "Conventions for github.com/fmind repos in ~/fmind: Go-first stack choice, lean solo defaults, shared CI/security baseline."
---

# Fmind Repositories

Work on `github.com/fmind/*` repos under `~/fmind/<repo>` as a solo maintainer favoring simple, static, low-upkeep code.

## Stack Choice

Default personal `github.com/fmind/*` repos to fast, static Go first, using Python only when data or ecosystems require it and keeping shell minimal.

Client repositories always follow the client's mandated stack.

| Priority            | Default                 | When to use                                                                       |
| :------------------ | :---------------------- | :-------------------------------------------------------------------------------- |
| 1. Compiled tools   | Go                      | Default for CLIs, APIs, services, repo tasks, and tests (`CGO_ENABLED=0`, stdlib) |
| 2. Scripts and data | Python                  | Only when needed: ML, data, notebooks, or Python-only ecosystems (`uv`, PEP 723)  |
| 3. Short glue       | POSIX `sh` / Bash       | Last resort: thin bootstrap, hooks, and wrappers under ~100 lines (avoid logic)   |
| Web UI exception    | HTML / CSS / vanilla JS | Browser UIs without `npm` (standalone Tailwind if needed)                         |
| TypeScript fallback | `biome` + Node          | Runtimes requiring TypeScript (`node --test`, minimal deps)                       |

## Solo Defaults

- **Private lean start**: Default new repos to private and Lean in [bootstrap](../github/references/bootstrap.md), using MIT for public code and `fmind/.github` defaults.
- **Minimal docs and toolchain**: Start with `README.md` plus GitHub Releases, pinning tools in `mise.toml` ([mise](../mise/SKILL.md)).
- **Shared CI and delivery**: Pin Actions SHAs with `arbitre`, `.betterleaks.toml`, and Dependabot ([ci-cd](../github/references/ci-cd/GUIDE.md)).
- **Signed pushes and taps**: Push signed commits after `mise run all` ([git-delivery](../git-delivery/SKILL.md)), shipping Go CLIs via `fmind/homebrew-tap` and `fmind/scoop-bucket`.
- **Solo scale compass**: Favor SRE simplicity, safe primitives, fakes, and Cloud Run with IAP/WIF.
- **Skip heavy stacks**: Skip Bazel, monorepos, gRPC everywhere, GKE, Spanner, and Apigee by default.
- **Cross-repo alignment**: Run [alignment](references/alignment.md) across `~/fmind/*` and `~/brain/*` without adding `dot` dependencies to other repos.
