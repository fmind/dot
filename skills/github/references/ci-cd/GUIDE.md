---
name: ci-cd
description: "Wire Python CI, scheduled security scans, and OIDC PyPI/OCI/Pages CD."
---

# GitHub Actions for Python

CI runs [mise](../../../mise/SKILL.md) `all` to match [lefthook](../../../git-delivery/references/lefthook.md), while CD publishes packages, OCI images, or release-synced docs from `v*` tags via OIDC ([PyPI, OCI & Pages CD](references/cd.md)).

## Workflow

### 1. Add CI

- On personal `fmind/*` repos, use SHA-pinned `fmind/.github/actions/setup-mise@<sha> # v2.1.0` inside [ci.yml](templates/ci.yml) (`UV_NO_EDITABLE: "1"`, `UV_MALWARE_CHECK=1 uv sync --all-groups --locked`, `mise run all`, PR `uv.lock` `uv audit --locked`, and clean `git status --porcelain`). On client repos, use SHA-pinned `jdx/mise-action`.
- When `cd.yml` calls `ci.yml` via `workflow_call`, give `ci.yml` a literal concurrency prefix (`ci-...`) and `cancel-in-progress: ${{ github.ref != 'refs/heads/main' && !startsWith(github.ref, 'refs/tags/') }}` so `ci.yml` never collides with `cd-` on tags.

### 2. Add scheduled security scans

- Copy [security.yml](templates/security.yml) to run weekly full-history `betterleaks git`, `uv audit --locked`, and `jactionlint --online=strict` inline (keeping `mise.toml` free of hidden CI-only tasks); on personal `fmind/*` repos, swap `jdx/mise-action` for SHA-pinned `fmind/.github/actions/setup-mise@<sha> # v2.1.0` with `tools: uv betterleaks jactionlint shellcheck` and `cache: false`.
- Add Trivy inline in `security.yml` ([trivy](../../../code-security/references/trivy/GUIDE.md)) for containers, IaC, or non-`uv` locks, and replace the `uv audit` step (and `uv` tool pin) with Trivy on non-Python repos such as pure OpenTofu modules.
- For optional PR commit-range secret detection before merge, run `betterleaks git` on `pull_request` with `fetch-depth: 0` (pass `--config .betterleaks.toml` only when `.betterleaks.toml` holds narrow commit-scoped rules without directory skips).

```bash
# optional PR commit-range secret check:
betterleaks git --redact=100 --verbose --no-banner --log-opts="${BASE_SHA}..${HEAD_SHA}"
```

### 3. Add optional CD

- Follow [PyPI, OCI & Pages CD](references/cd.md) and copy the matching target template ([cd-pypi.yml](templates/cd-pypi.yml), [cd-container.yml](templates/cd-container.yml) plus [image-platforms.py](templates/image-platforms.py), or [cd-pages.yml](templates/cd-pages.yml)) to `.github/workflows/cd.yml`.

### 4. Wire linting and Dependabot

- Copy [jactionlint.yaml](../../templates/jactionlint.yaml) and [dependabot.yml](../../templates/dependabot.yml), pin `jactionlint` and `shellcheck`, and run `jactionlint` inside `check` ([jactionlint](../jactionlint.md)).
- Call local composite actions via `uses: $/.github/actions/<name>` on runners `>=2.336.0` (else `./` with `# jactionlint ignore=self-repository`) and set `directories: ["/", "/.github/actions/**/*"]` ([dependabot](../dependabot.md)).

### 5. Verify workflows

- Run `mise run all` ([dirty-tree rule](../../../mise/SKILL.md#gotchas)), and apply risk-gated security review per [subagent](../../../subagent/SKILL.md) on workflow or OIDC auth changes.

## Principles

- **Simple steps, locked installs, least privilege**: Keep each `run:` step to one short command calling `mise run <task>` or a checked script (avoid inline YAML shell blobs outside minimal `$GITHUB_OUTPUT`/`$GITHUB_STEP_SUMMARY` plumbing). Pass `install_args: --locked` on `jdx/mise-action` (`cache: true` in CI, `cache: false` in deploy and weekly security scans) or reuse `fmind/.github/actions/setup-mise@<sha>` on personal repos, set top-level `permissions: {}` with minimal job scopes, `MISE_LOCKED: "1"`, `UV_LOCKED: "1"`, and `UV_NO_EDITABLE: "1"`, and avoid bare `uvx`.
- **Pin actions immutably**: Standardize on `<owner>/<repo>@<sha> # vX.Y.Z` (`jactionlint` enforces full SHAs and version comments). Dependabot refreshes Actions monthly (7-day cooldown) and patches lockfile CVEs, while [upgrade-tools](../../../mise/references/upgrade-tools/GUIDE.md) owns planned upgrades.
- **Libraries (opt-in)**: Keep standalone CLIs and apps on the single `mise run all` gate in [ci.yml](templates/ci.yml). On published libraries, optionally add a `compat` matrix (`requires-python` floor) and a `lowest` job (`UV_LOCKED=0 UV_MALWARE_CHECK=1 uv run --isolated --preview-features malware-check --no-build --resolution lowest-direct --no-dev --with pytest ... pytest -q`).

## Gotchas

- **Injection and full-history scans**: Bind `${{ ... }}` via `env:` ([jactionlint](../jactionlint.md)), and keep `fetch-depth: 0` secret scans in scheduled `security.yml` with `timeout-minutes`.
- **AI inputs and untrusted PRs**: `env:` never stops prompt injection. Default to read-only jobs, withhold secrets and `id-token: write` on untrusted PRs, audit write sinks carefully, and prove findings locally ([code-security](../../../code-security/references/code-review/GUIDE.md)).
- **Agentic workflows (`gh-aw`)**: Pin `gh extension install github/gh-aw --pin <tag>` and review `.github/workflows/*.lock.yml` as supply-chain artifacts (narrow `jactionlint` ignores to locks). Start with `staged: true`, `max-turns`, and credit caps, and require authority before `gh aw run`, unstaged safe outputs, `--push`, or `--auto-merge-prs` ([gh-aw](https://github.com/github/gh-aw)).
- **Tag-calling composite actions**: Under `sha_pinning_required`, nested `@v*` actions fail, so call the CLI directly.

## Documentation

- [PyPI, OCI & Pages CD](references/cd.md)
- [GitHub Actions](https://docs.github.com/actions)
- [Trusted Publishers](https://docs.pypi.org/trusted-publishers/)
- [gh-action-pypi-publish](https://github.com/pypa/gh-action-pypi-publish)
- [build-push-action](https://github.com/docker/build-push-action)
- Companion skills: [python/foundation](../../../python/references/foundation/GUIDE.md), [jactionlint](../jactionlint.md), [trivy](../../../code-security/references/trivy/GUIDE.md), [containerize](../../../infra/references/containerize/GUIDE.md).
