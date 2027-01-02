---
name: ci-cd
description: "Wire Go and Python CI, scheduled security scans, GoReleaser/PyPI CD, and arbitre workflow linting."
---

# GitHub Actions CI/CD & `arbitre`

CI runs [mise](../../mise/SKILL.md) `all` to match [lefthook](../../git-delivery/references/lefthook.md), while CD publishes from `v*` tags gated on `ci.yml` via `workflow_call`.

Workflow templates use major tags (`@v7`, `@v5`) for durability, so always run `arbitre update --apply` after copying a template to freeze exact 40-hex commit SHAs.

## Workflow

### 1. Add CI and scheduled security

- Copy [ci-go.yml](../templates/workflows/ci-go.yml) (Go, Linux default) or [ci-python.yml](../templates/workflows/ci-python.yml) (Python) to `.github/workflows/ci.yml`.
- For cross-OS Go CLIs, add a `macos-26` / `windows-2025` matrix running `mise run test`, copy [gitattributes](../templates/gitattributes) to `.gitattributes`, add `"windows-x64"` to `lockfile_platforms`, and scope `os = ["linux", "macos"]` only on tools lacking Windows assets.
- Copy [security.yml](../templates/workflows/security.yml) (`cache: false`), adding [trivy](../../code-security/references/trivy.md) only for containers, IaC, or non-`uv` locks.

### 2. Add CD, `arbitre`, and Dependabot

- Copy [arbitre.yaml](../templates/arbitre.yaml) to `.github/arbitre.yaml` and [dependabot.yml](../templates/dependabot.yml) per [dependabot](dependabot.md), calling local actions via `$/`.
- Pin SHAs with `arbitre update --apply`, run `mise run all`, and run risk-gated review per [subagent](../../subagent/SKILL.md) on OIDC/WIF, publish/deploy, or untrusted-trigger workflow changes.

## Continuous delivery patterns

- **GoReleaser binaries (primary)**: Copy [cd-goreleaser.yml](../templates/workflows/cd-goreleaser.yml) to `.github/workflows/cd.yml` for CI-gated `v*` releases, `actions/attest` on `dist/checksums.txt`, and `proxy.golang.org` warming ([go/release](../../go/references/release.md)).
- **Package taps (opt-in)**: Append a minimal `publish-taps` job (`environment: release`, `permissions: {}`, non-prerelease tags only) dispatching `update.yml` via `WORKFLOW_DISPATCH_TOKEN` with `REPO`, `WORKFLOW`, and `TOOL` in step `env:` so [verify_release.py](../../git-delivery/scripts/verify_release.py) auto-discovers targets. Skip archive checks, latest-tag queries, and bash retry loops in `cd.yml` because GoReleaser fails closed on hooks/builds, receiving tap repos enforce SLSA provenance, archive checks, and SemVer monotonicity, and `publish-taps` is idempotent on rerun.
- **Go libraries**: Gate on `ci.yml`, use `cache: false`, `minimum_release_age: 2d`, `MISE_LOCKED_VERIFY_PROVENANCE: "1"`, and `install_args: --locked -- go`, run `gh release create "$TAG" --verify-tag --title "$TAG" --notes-from-tag`, and warm the proxy with `GOPROXY=https://proxy.golang.org go list -m "$(go list -m)@${TAG}"`.
- **Cloud Run services**: Use [gcloud/cloud-run](../../gcloud/references/cloud-run.md) for WIF builds, Trivy scans, attestations, and image-only deploys on OpenTofu-managed services.
- **Python PyPI & Docs sites**: Build `dist/` in a `cache: false` job verifying tag-version match and publish via `pypa/gh-action-pypi-publish` (`pypi` environment, PEP 740 attestations), and use [docs.yml](../../docs/templates/site/docs.yml) on `main` for Zensical sites.

```yaml
publish-taps:
  name: Publish package manifests
  needs: release
  if: ${{ !contains(github.ref_name, '-') }}
  runs-on: ubuntu-26.04
  timeout-minutes: 5
  environment: release
  permissions: {}
  steps:
    - name: Trigger Homebrew tap update
      env:
        GH_TOKEN: ${{ secrets.WORKFLOW_DISPATCH_TOKEN }}
        TAG: ${{ github.ref_name }}
        REPO: <owner>/homebrew-tap
        WORKFLOW: update.yml
        TOOL: <tool>
      run: >-
        gh api -X POST "repos/${REPO}/actions/workflows/${WORKFLOW}/dispatches"
        -f "ref=main"
        -f "inputs[tool]=${TOOL}"
        -f "inputs[tag]=${TAG}"
```

## `arbitre` workflow linting

Lint `.github/workflows/*.{yml,yaml}`, composite actions, Dependabot configs, and `actions.lock` using `.github/arbitre.yaml` (inspect active rules via `arbitre --list-rules`):

```bash
arbitre                     # offline gate in check
arbitre --online=strict     # scheduled audit (needs GH_TOKEN)
arbitre update --diff       # inspect SHA updates using arbitre.yaml defaults
arbitre --fix               # mechanical fixes (review diff)
```

- **Narrow ignores**: Use `ignores:` (`rule`, `file`, `reason`, plus `expires:`) or `# arbitre ignore=RULE`, never disabling `unpinned-uses` globally.
- **Urgent CVE cooldown override**: Because [arbitre.yaml](../templates/arbitre.yaml) sets `strict-exit: true`, `action-release-cooldown: warn` also exits `1`, so add a temporary `expires:` ignore when pinning with `--min-age=0`.
- **Keep `--online` off local and PR gates**: Reserve `--online` for scheduled audits with `GH_TOKEN` to avoid the 60 req/hr unauthenticated cap.
- **`pull_request_target` default block**: Scope exceptions per file via [event policy](https://docs.github.com/en/actions/how-tos/administer/control-workflow-execution).

## Principles & gotchas

- **Simple locked steps**: Use one `mise run <task>` per `run:`, top-level `permissions: {}`, `GOTOOLCHAIN: local` (Go) or `UV_LOCKED: "1"` and `UV_NO_EDITABLE: "1"` (Python).
- **Locked provenance**: Set `MISE_LOCKED: "1"` everywhere and `locked_verify_provenance = true` in `mise.toml` (covering local and cached CI installs), relying on SHA-pinned `jdx/mise-action` plus `minimum_release_age: 2d` instead of manual `version:` pins and reserving `cache: false` plus `MISE_LOCKED_VERIFY_PROVENANCE: "1"` for privileged `cd.yml`, `security.yml`, `update.yml`, and deploy workflows.
- **Concurrency & cancel guard**: Keep literal prefix `ci-${{ github.event.pull_request.number || github.ref }}` and `cancel-in-progress: ${{ github.ref != 'refs/heads/main' && !startsWith(github.ref, 'refs/tags/') }}` so CD `workflow_call` runs never collide or cancel.
- **Injection and history scans**: Bind `${{ ... }}` via `env:`, keep `fetch-depth: 0` secret scans in `security.yml` with `timeout-minutes`, keep untrusted PR jobs read-only without secrets or `id-token: write`, and audit AI agent workflows per [deep-audit](../../code-security/references/deep-audit.md#agentic-cicd-workflow-audit).
- **Composite actions**: Under `sha_pinning_required`, nested `@v*` actions fail, so call CLIs directly.
