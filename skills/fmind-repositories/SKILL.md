---
name: fmind-repositories
description: "Conventions for github.com/fmind repos in ~/fmind: Go-first stack choice, lean solo defaults, shared CI/security baseline."
---

# Fmind Repositories

Work on `github.com/fmind/*` repos under `~/fmind/<repo>` as a solo maintainer optimizing for simple, static, low-upkeep code.

## Stack Choice

Use Go first, Python second, POSIX `sh` or Bash third for short glue, and `npm` only for native UIs or browser QA (`playwright`, `lighthouse`).

| Priority            | Default                 | When to use                                                                             | Why                                                                                            |
| :------------------ | :---------------------- | :-------------------------------------------------------------------------------------- | :--------------------------------------------------------------------------------------------- |
| 1. Compiled tools   | Go                      | CLIs, tools, APIs, services, repo tasks, tests, `fmind/dot` `dot tool` helpers          | Static `CGO_ENABLED=0` binaries, stdlib first, fast, low upkeep                                |
| 2. Scripts and data | Python                  | ML, data, notebooks, existing Python repos, portable non-`fmind/` scripts and templates | Cleaner than Bash, stdlib first, `uv`-locked PEP 723 or projects without depending on `dot`    |
| 3. Short glue       | POSIX `sh` / Bash       | Thin bootstrap, hooks, and command wrappers under ~100 lines                            | Minimal boilerplate, graduating to an internal Go CLI or portable Python script as logic grows |
| Web UI exception    | HTML / CSS / vanilla JS | Browser UIs without `npm` (plus standalone Tailwind if needed)                          | Zero JS build chain, using JS/TS toolchains only when a runtime strictly requires them         |
| TypeScript fallback | `biome` + `tsgo` + Node | Extensions or tools requiring a TypeScript runtime (`fmind/pi-extensions`)              | `mise`-pinned `biome`, `typescript-go`, and `node --test` coverage with zero `npm install`     |

## Solo Defaults

### Keep projects small

- **Default to private and MIT**: Start new repos private at the Lean tier in [bootstrap](../github/references/bootstrap.md), using MIT for public code.
- **Prefer proven tools**: Use stdlib or popular dependencies clearing [engineering/craft](../engineering/references/craft.md).
- **Keep scope tight**: Favor small single-purpose repos and archive inactive ones instead of carrying lukewarm maintenance.
- **Start docs minimal**: Begin with a short `README.md`, publish notes on GitHub Releases, and add `AGENTS.md` or docs sites only when earned.
- **Use one toolchain**: Declare pinned tools and tasks in `mise.toml` with a committed `mise.lock` per [mise](../mise/SKILL.md).

### Shared baseline

- **Inherit `fmind/.github`**: Reuse shared community health defaults on public repos instead of duplicating boilerplate.
- **Standard CI and security**: Pin GitHub Actions to full SHAs checked by `arbitre`, scan with `.betterleaks.toml`, and keep Dependabot security-only plus monthly bumps.
- **Sign and push cleanly**: Push signed commits to `main` after `mise run all` on solo repos (squash merges on PRs) with immutable release tags.
- **Publish binaries via taps**: Ship public Go CLIs via GoReleaser to `fmind/homebrew-tap` and `fmind/scoop-bucket` (dotfiles ship via `install.sh` and Releases).

### Solo scale compass

- **Adopt at solo scale**: SRE simplicity, safe primitives (`os.Root`, `templ`, `sqlc`, nonces), fakes over mocks, Small CLs, and Cloud Run with IAP/WIF.
- **Skip hyperscale tax**: Avoid Bazel, monorepos, Protobuf/gRPC everywhere, `go-safeweb`, GKE, Spanner, Apigee, and heavy DORA dashboards by default.

## Routing

- **New repo and settings**: Follow [bootstrap](../github/references/bootstrap.md), [repository](../github/references/repository.md), and [project-license](../github/references/project-license/GUIDE.md).
- **Language guides**: Pair [engineering](../engineering/SKILL.md) with [go](../go/SKILL.md), [python](../python/SKILL.md), [shell](../shell/SKILL.md), or [web-frontend](../web-frontend/SKILL.md).
- **Workflows, security, and delivery**: Use [arbitre](../github/references/arbitre.md), [ci-cd](../github/references/ci-cd/GUIDE.md), [code-security](../code-security/SKILL.md), and [git-delivery](../git-delivery/SKILL.md).
- **Cross-repo alignment**: Run [alignment](references/alignment.md) across `~/fmind/*` and `~/brain/*` without adding `dot` dependencies to other repos.
