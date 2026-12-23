---
name: fmind-repositories
description: "Conventions for github.com/fmind repos in ~/fmind: Go-first stack choice, lean solo defaults, shared CI/security baseline."
---

# Fmind Repositories

Work on `github.com/fmind/*` repositories checked out under `~/fmind/<repo>` as a solo freelance maintainer optimizing for simple, static, low-upkeep code.

## Stack Choice

Follow a strict priority order for new work: Go first, Python second when Go does not fit, POSIX `sh` or Bash third for short OS glue, and avoid JavaScript or `npm` outside native browser UIs.

| Priority            | Default                 | When to use                                                                              | Why                                                                                        |
| :------------------ | :---------------------- | :--------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------- |
| 1. Compiled tools   | Go                      | CLIs, tools, APIs, services, repo tasks, tests                                           | Static `CGO_ENABLED=0` binaries, stdlib first, fast, low upkeep                            |
| 2. Scripts and data | Python                  | Portable skill scripts (`python3 -I` stdlib), ML, data, notebooks, existing Python repos | Cleaner than Bash. Stdlib first, `uv`-locked PEP 723 or projects only when deps are needed |
| 3. Short glue       | POSIX `sh` / Bash       | Thin bootstrap, hooks, and command wrappers under ~100 lines                             | Minimal boilerplate. Graduate to Python once branching or JSON/YAML grows                  |
| Web UI exception    | HTML / CSS / vanilla JS | Browser UIs without `npm` (and standalone Tailwind if needed)                            | Zero JS build chain. Use JS/TS toolchains only when a runtime strictly requires them       |

## Solo Defaults

### Keep projects small

- **Default to private and MIT**: Start new repositories private at the Lean tier from [bootstrap](../github/references/bootstrap.md), and default public code to MIT per [project-license](../github/references/project-license/GUIDE.md).
- **Prefer proven tools over reinvention**: Use stdlib where simple, and adopt reliable dependencies with a strong security track record per [engineering/craft](../engineering/references/craft.md) instead of rebuilding solved problems.
- **Keep scope tight and archive fast**: Favor small single-purpose repositories, and archive inactive ones instead of carrying lukewarm maintenance.
- **Start docs minimal**: Begin with a short `README.md` only, publishing release notes on GitHub Releases instead of duplicating a `CHANGELOG.md`, and add `AGENTS.md` or a docs site only when complexity or external users earn them.
- **Use one canonical toolchain**: Declare pinned tools and tasks in `mise.toml` with a committed `mise.lock` per [mise](../mise/SKILL.md).

### Shared baseline

- **Inherit `fmind/.github`**: Reuse `fmind/.github` community health defaults on public repositories instead of duplicating boilerplate.
- **Apply standard CI and security**: Pin GitHub Actions to full commit SHAs checked by `arbitre`, scan with one `.betterleaks.toml`, and keep Dependabot security-only plus monthly Actions bumps.
- **Deliver cleanly**: Sign commits and tags, push signed commits directly to `main` after `mise run all` on solo repos (allowing squash merges only when PRs are used), keep release tags immutable, and publish via OIDC Trusted Publishing or GoReleaser. For public Go CLIs and other end-user Go binaries, publish to both `fmind/homebrew-tap` (`homebrew_casks`) and `fmind/scoop-bucket` (`scoops`). Dotfiles repositories like `fmind/dot` ship via GitHub Releases and `install.sh` instead because `dot` deploys alongside the chezmoi source tree.

## Routing

- **New repo and settings**: Follow [bootstrap](../github/references/bootstrap.md), [repository](../github/references/repository/GUIDE.md), and [project-license](../github/references/project-license/GUIDE.md).
- **Language guides**: Pair [engineering](../engineering/SKILL.md) with [go](../go/SKILL.md), [python](../python/SKILL.md), [shell](../shell/SKILL.md), or [web-frontend](../web-frontend/SKILL.md).
- **Workflows, security, and delivery**: Use [arbitre](../github/references/arbitre.md), [ci-cd](../github/references/ci-cd/GUIDE.md), [code-security](../code-security/SKILL.md), and [git-delivery](../git-delivery/SKILL.md).

## Documentation

- [fmind/.github](https://github.com/fmind/.github)
- [github.com/fmind](https://github.com/fmind)
