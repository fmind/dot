---
name: ci-cd
description: "Wire Python CI, scheduled security scans, and OIDC PyPI/OCI/Pages CD."
---

# GitHub Actions for Python

CI runs [mise](../../../mise/SKILL.md) `all` to match [lefthook](../../../git-delivery/references/lefthook.md). CD publishes packages, OCI images, or release-synced docs from `v*` tags via OIDC ([PyPI, OCI & Pages CD](references/cd.md)).

## Workflow

1. **Add CI**: on personal `fmind/*` repos, use `fmind/.github/actions/setup-mise@v2.0.0` with exact semver tags locked in `.github/workflows/actions.lock` inside [ci.yml](templates/ci.yml) (`mise run all` + clean `git status --porcelain`). On client or employer repos (where external `uses:` or `gh-actions-lock` may be restricted), use SHA-pinned `jdx/mise-action` in [ci.yml](templates/ci.yml). When `cd.yml` calls `ci.yml` via `workflow_call`, give `ci.yml` a literal concurrency prefix (`ci-...`) and `cancel-in-progress: ${{ github.ref != 'refs/heads/main' && !startsWith(github.ref, 'refs/tags/') }}` so `ci.yml` never collides with `cd-` on tags.
1. **Add scheduled scans**: on personal `fmind/*` repos, call SHA-pinned `fmind/.github/.github/workflows/mise-security.yml@<sha> # v2.0.0` (`gh-actions-lock` locks step actions only, not job-level reusable workflow calls; include `github:github/gh-actions-lock` in `tools:` when using `actions.lock`). On client or standalone repos, copy [security.yml](templates/security.yml) (`check:leaks:full` via [betterleaks](../../../code-security/references/betterleaks.md), `check:network`, online audit). Add `trivy` + `check:scan` ([trivy](../../../code-security/references/trivy/GUIDE.md)) only for containers, IaC, or non-`uv` locks. For PR commit-range secret detection before merge, optionally add `betterleaks git --config .betterleaks.toml --redact=100 --verbose --no-banner --log-opts="${BASE_SHA}..${HEAD_SHA}"` on `pull_request` (with `fetch-depth: 0`).
1. **Add CD (optional)**: follow [PyPI, OCI & Pages CD](references/cd.md) for [cd.yml](templates/cd.yml), [image-platforms.py](templates/image-platforms.py), and `ENABLE_DEPLOY_*`.
1. **Wire linting & Dependabot**: copy [jactionlint.yaml](../../templates/jactionlint.yaml) and [dependabot.yml](../../templates/dependabot.yml), pin `jactionlint` + `shellcheck`, and wire `check:actions` ([jactionlint](../jactionlint.md)). When adding a local composite action under `.github/actions/`, call it via `uses: $/.github/actions/<name>` on runners `>=2.336.0` (otherwise keep `./` with `# jactionlint ignore=self-repository`) and set `directories: ["/", "/.github/actions/**/*"]` ([dependabot](../dependabot.md)).
1. **Verify**: run `mise run all` ([dirty-tree rule](../../../mise/SKILL.md#gotchas)), applying risk-gated security review per [subagent](../../../subagent/SKILL.md) on workflow or OIDC auth changes.

## Principles

- **Simple steps, locked installs, least privilege**: keep each `run:` step to one short command delegating to `mise run <task>` (or a checked script), avoiding inline shell blobs, loops, or branching in YAML except minimal workflow plumbing (such as writing `$GITHUB_OUTPUT` or `$GITHUB_STEP_SUMMARY`). Pass `install_args: --locked` on `jdx/mise-action` (`cache: true` in CI, `cache: false` in deploy) or reuse `fmind/.github/actions/setup-mise@<sha>` on personal repos. Set top-level `permissions: {}` (grant minimal job scopes) and `UV_LOCKED: "1"`, and avoid bare `uvx`.
- **Pin actions immutably & lock transitives**: on personal `fmind/*` repos, standardize on exact semver tags locked in `.github/workflows/actions.lock` via `gh-actions-lock` (`--verify-local` offline in `check:actions`, `--verify` online in `check:actions:online`). Keep `<owner>/<repo>@<sha> # vX.Y.Z` for `fmind/.github` internals and standalone/client repos. [gh-actions-lock](https://github.com/github/gh-actions-lock) locks transitive composite-action deps and flags bare SHAs with `sha-as-ref`. Dependabot patches CVEs and [upgrade-tools](../../../mise/references/upgrade-tools/GUIDE.md) bumps the rest.
- **Libraries & PR coverage**: on published Python libraries, add a `compat` Python matrix job (`requires-python` floor) and a `lowest` job (`UV_LOCKED=0 UV_MALWARE_CHECK=1 uv run --isolated --preview-features malware-check --no-build --resolution lowest-direct --no-dev --with pytest ... pytest -q`) plus isolated `test:wheel` smoke checks. Starter [ci.yml](templates/ci.yml) runs `mise run check:test-diff` ([testing](../../../python/references/testing/GUIDE.md#workflow)) on `pull_request` with `fetch-depth: 0` and posts `.cache/diff-cover.md` to `$GITHUB_STEP_SUMMARY` guarded by `!cancelled()`.

## Gotchas

- **Injection & full-history scans**: bind `${{ ... }}` via `env:` ([jactionlint](../jactionlint.md)). Keep `fetch-depth: 0` secret scans in scheduled `security.yml` with `timeout-minutes`.
- **AI inputs & untrusted PRs**: `env:` never stops prompt injection. Default to read-only jobs, withhold secrets/`id-token: write` on untrusted PRs, audit write sinks carefully, and prove findings locally ([code-security](../../../code-security/references/code-review/GUIDE.md)).
- **Agentic workflows (`gh-aw`)**: pin `gh extension install github/gh-aw --pin <tag>`, review `.github/workflows/*.lock.yml` as supply-chain artifacts (narrow `jactionlint` ignores to locks), start with `staged: true`, `max-turns`, and credit caps, and require authority before `gh aw run`, unstaged safe outputs, `--push`, or `--auto-merge-prs` ([gh-aw](https://github.com/github/gh-aw)).
- **Tag-calling composite actions**: under `sha_pinning_required`, nested `@v*` actions fail. Call the CLI directly.

## References

- [PyPI, OCI & Pages CD](references/cd.md) · [Actions](https://docs.github.com/actions) · [Trusted Publishers](https://docs.pypi.org/trusted-publishers/) · [publish action](https://github.com/pypa/gh-action-pypi-publish) · [build-push](https://github.com/docker/build-push-action)
- Companions: [python/foundation](../../../python/references/foundation/GUIDE.md), [jactionlint](../jactionlint.md), [trivy](../../../code-security/references/trivy/GUIDE.md), [containerize](../../../infra/references/containerize/GUIDE.md).
