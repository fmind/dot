---
name: ci-cd
description: "Wire Python and Go CI, scheduled security scans, and OIDC PyPI/OCI/Pages/GoReleaser CD."
---

# GitHub Actions for Python & Go

CI runs [mise](../../../mise/SKILL.md) `all` to match [lefthook](../../../git-delivery/references/lefthook.md), while CD publishes from `v*` tags.

## Workflow

### 1. Add CI and scheduled security

- Copy [ci.yml](templates/ci.yml) (Python) or [ci-go.yml](templates/ci-go.yml) (Go) using `jdx/mise-action` with `min_version`, `minimum_release_age: 2d`, and lockfile-only caching.
- Keep a literal `ci-...` concurrency group with `cancel-in-progress: ${{ github.ref != 'refs/heads/main' && !startsWith(github.ref, 'refs/tags/') }}`.
- Copy [security.yml](templates/security.yml) (`cache: false`), adding [trivy](../../../code-security/references/trivy/GUIDE.md) only for containers, IaC, or non-`uv` locks.

### 2. Add CD, linting, and Dependabot

- Copy package, image, or Pages CD templates via [cd](cd.md).
- Copy [arbitre.yaml](../../templates/arbitre.yaml) and [dependabot.yml](../../templates/dependabot.yml), calling local actions via `$/` per [arbitre](../arbitre.md) and [dependabot](../dependabot.md).
- Run `mise run all` per the [dirty-tree rule](../../../mise/SKILL.md#gotchas) and risk-gated review per [subagent](../../../subagent/SKILL.md) on workflow or OIDC changes.

## Principles

- **Simple locked steps**: Use one `mise run <task>` per `run:`, top-level `permissions: {}`, `UV_LOCKED: "1"`, and `UV_NO_EDITABLE: "1"`.
- **Locked provenance**: Follow [tool-versions](../../../mise/references/tool-versions.md) for `MISE_LOCKED` and uncached provenance verification.
- **Libraries (opt-in)**: Add `compat` (`requires-python` floor) and `lowest` (`--resolution lowest-direct`) jobs on published Python libraries.
- **Immutable pins**: Pin actions to `<owner>/<repo>@<sha> # vX.Y.Z`, splitting monthly Dependabot bumps from planned [upgrade-tools](../../../mise/references/upgrade-tools.md).

## Gotchas

- **Injection and history scans**: Bind `${{ ... }}` via `env:` per [arbitre](../arbitre.md), and keep `fetch-depth: 0` secret scans in `security.yml` with `timeout-minutes`.
- **Untrusted PRs**: Default to read-only jobs without secrets or `id-token: write`, proving findings locally per [code-security](../../../code-security/references/code-review.md).
- **Composite actions**: Under `sha_pinning_required`, nested `@v*` actions fail, so call CLIs directly.
- **`gh-aw` supply chain**: Pin `gh extension install github/gh-aw --pin <tag>`, review `*.lock.yml`, and bound runs with `staged: true`, `max-turns`, and credit caps.
