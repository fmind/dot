---
name: ci-cd
description: "Wire Go and Python CI, scheduled security scans, and GoReleaser CD."
---

# GitHub Actions for Go & Python

CI runs [mise](../../../mise/SKILL.md) `all` to match [lefthook](../../../git-delivery/references/lefthook.md), while CD publishes from `v*` tags.

Workflow templates use major tags (`@v7`, `@v5`) for durability.

Always run `arbitre update --apply` after copying a template so the target repo freezes exact 40-hex commit SHAs.

## Workflow

### 1. Add CI and scheduled security

- Copy [ci-go.yml](../../templates/workflows/ci-go.yml) (Go, Linux default) or [ci-python.yml](../../templates/workflows/ci-python.yml) (Python) to `.github/workflows/ci.yml`.
- For cross-OS Go CLIs, add a `macos-26` / `windows-2025` matrix running `mise run test`.
- Add `"windows-x64"` to `lockfile_platforms` and scope Unix-only linters with `os = ["linux", "macos"]`.
- Copy [security.yml](../../templates/workflows/security.yml) (`cache: false`), adding [trivy](../../../code-security/references/trivy.md) only for containers, IaC, or non-`uv` locks.

### 2. Add CD, linting, and Dependabot

- Copy GoReleaser CD or review release patterns via [cd](cd.md).
- Copy [arbitre.yaml](../../templates/arbitre.yaml) and [dependabot.yml](../../templates/dependabot.yml), calling local actions via `$/` per [arbitre](../arbitre.md) and [dependabot](../dependabot.md).
- Pin SHAs with `arbitre update --apply`, run `mise run all`, and run risk-gated review per [subagent](../../../subagent/SKILL.md) on workflow or OIDC changes.

## Principles

- **Simple locked steps**: Use one `mise run <task>` per `run:` and top-level `permissions: {}`.
- **Locked toolchains**: Set `GOTOOLCHAIN: local` for Go, or `UV_LOCKED: "1"` and `UV_NO_EDITABLE: "1"` for Python.
- **Locked provenance**: Set `MISE_LOCKED: "1"` everywhere and `MISE_LOCKED_VERIFY_PROVENANCE: "1"` on every uncached (`cache: false`) CI/CD job.
- **Literal concurrency prefix**: Keep `ci-${{ github.event.pull_request.number || github.ref }}` so `workflow_call` CD runs never collide.
- **Cancel guard**: Use `cancel-in-progress: ${{ github.ref != 'refs/heads/main' && !startsWith(github.ref, 'refs/tags/') }}` so CD runs never cancel.
- **Immutable pins**: Pin every action in real repos to `<owner>/<repo>@<sha> # vX.Y.Z` via `arbitre update --apply` and monthly Dependabot PRs.

## Gotchas

- **Injection and history scans**: Bind `${{ ... }}` via `env:` per [arbitre](../arbitre.md), and keep `fetch-depth: 0` secret scans in `security.yml` with `timeout-minutes`.
- **Untrusted PRs**: Default to read-only jobs without secrets or `id-token: write`, proving findings locally per [code-security](../../../code-security/references/code-review.md).
- **Composite actions**: Under `sha_pinning_required`, nested `@v*` actions fail, so call CLIs directly.
