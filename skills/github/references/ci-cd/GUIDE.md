---
name: ci-cd
description: "Wire Python and Go CI, scheduled security scans, and OIDC PyPI/OCI/Pages/GoReleaser CD."
---

# GitHub Actions for Python & Go

CI runs [mise](../../../mise/SKILL.md) `all` to match [lefthook](../../../git-delivery/references/lefthook.md), while CD publishes artifacts from `v*` tags.

## Workflow

### 1. Add CI

- Copy [ci.yml](templates/ci.yml) for Python or [ci-go.yml](templates/ci-go.yml) for Go (both use `jdx/mise-action` directly with `min_version`, `minimum_release_age: 2d`, and lockfile-only caching).
- Keep a literal `ci-...` concurrency group with `cancel-in-progress: ${{ github.ref != 'refs/heads/main' && !startsWith(github.ref, 'refs/tags/') }}` so `cd.yml` tag runs never collide.

### 2. Add scheduled security scans

- Copy [security.yml](templates/security.yml) or [security-go.yml](templates/security-go.yml) for weekly `betterleaks git`, dependency audits, and `arbitre --online=strict --strict-exit` (`cache: false`).
- Copy [codeql.yml](../../../code-security/templates/codeql.yml) for CodeQL SAST (uncomment Go for manual builds).
- Add Trivy inline per [trivy](../../../code-security/references/trivy/GUIDE.md) for containers, IaC, or non-`uv` locks.

```bash
# optional PR commit-range secret check (requires fetch-depth: 0):
betterleaks git --config .betterleaks.toml --redact=100 --no-banner --revision="${BASE_SHA}..${HEAD_SHA}"
```

### 3. Add optional CD

- Follow [cd-packages](references/cd-packages.md) for PyPI, Go library, and GoReleaser templates.
- Follow [cd-deploy](references/cd-deploy.md) for OCI containers and GitHub Pages templates.

### 4. Wire linting and Dependabot

- Copy [arbitre.yaml](../../templates/arbitre.yaml) and [dependabot.yml](../../templates/dependabot.yml) (or [dependabot-go.yml](../../templates/dependabot-go.yml) for Go), pin `arbitre` and `shellcheck`, and run `arbitre` in `check` per [arbitre](../arbitre.md).
- Call local composite actions via `uses: $/.github/actions/<name>` on runners supporting self-repository syntax (else `./` with `# arbitre ignore=self-repository`) per [dependabot](../dependabot.md).

### 5. Verify workflows

- Run `mise run all` per the [dirty-tree rule](../../../mise/SKILL.md#gotchas), and run risk-gated security review per [subagent](../../../subagent/SKILL.md) on workflow or OIDC changes.

## Principles

### Execution and privilege

- **Simple steps**: Keep each `run:` step to one short `mise run <task>` or checked script.
- **Locked mise installs**: Set `min_version`, `minimum_release_age: 2d`, and `install_args: --locked` on `jdx/mise-action` with `cache: true` in CI and `cache: false` in deploy or scan jobs.
- **Minimal permissions and env**: Set `permissions: {}` with minimal job scopes, `MISE_LOCKED: "1"`, `UV_LOCKED: "1"`, `UV_NO_EDITABLE: "1"`, and avoid bare `uvx`.
- **Libraries (opt-in)**: Add `compat` (`requires-python` floor) and `lowest` (`--resolution lowest-direct`) jobs on published Python libraries.

### Pinning and upgrades

- **Pin actions immutably**: Standardize on `<owner>/<repo>@<sha> # vX.Y.Z` so `arbitre` enforces full SHAs and version comments.
- **Split upgrade ownership**: Dependabot refreshes Actions monthly and patches lockfile CVEs, while [upgrade-tools](../../../mise/references/upgrade-tools/GUIDE.md) owns planned upgrades.

## Gotchas

### Workflow security

- **Injection and history scans**: Bind `${{ ... }}` via `env:` per [arbitre](../arbitre.md), and keep `fetch-depth: 0` secret scans in `security.yml` with `timeout-minutes`.
- **Untrusted PRs and AI inputs**: Default to read-only jobs, withhold secrets and `id-token: write`, and prove findings locally per [code-security](../../../code-security/references/code-review/GUIDE.md).
- **Tag-calling composite actions**: Under `sha_pinning_required`, nested `@v*` actions fail, so call the CLI directly.

### Agentic workflows

- **Pin `gh-aw` supply chain**: Pin `gh extension install github/gh-aw --pin <tag>` and review `.github/workflows/*.lock.yml` as supply-chain artifacts.
- **Bound `gh-aw` authority**: Start with `staged: true`, `max-turns`, and credit caps before authorizing `gh aw run`, `--push`, or `--auto-merge-prs` per [gh-aw](https://github.com/github/gh-aw).

## Documentation

- [CD pipelines (PyPI & Go)](references/cd-packages.md)
- [CD pipelines (OCI & Pages)](references/cd-deploy.md)
- [GitHub Actions](https://docs.github.com/en/actions)
- [Trusted Publishers](https://docs.pypi.org/trusted-publishers/)
- [gh-action-pypi-publish](https://github.com/pypa/gh-action-pypi-publish)
- [build-push-action](https://github.com/docker/build-push-action)
- [python/foundation](../../../python/references/foundation/GUIDE.md)
- [arbitre](../arbitre.md)
- [codeql.yml](../../../code-security/templates/codeql.yml)
- [trivy](../../../code-security/references/trivy/GUIDE.md)
- [containerize](../../../infra/references/containerize/GUIDE.md)
