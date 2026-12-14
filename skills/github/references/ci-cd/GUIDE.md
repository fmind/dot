---
name: ci-cd
description: "Wire Python CI, scheduled security scans, and OIDC PyPI/OCI/Pages CD."
---

# GitHub Actions for Python

CI runs [mise](../../../mise/SKILL.md) `all` to match [lefthook](../../../git-delivery/references/lefthook.md), while CD publishes packages, OCI images, or release-synced docs from `v*` tags via OIDC ([PyPI, OCI & Pages CD](references/cd.md)).

## Workflow

### 1. Add CI

- Use SHA-pinned `fmind/.github/actions/setup-mise@<sha> # v2.1.0` on `fmind/*` repos (or `jdx/mise-action` on client repos) in [ci.yml](templates/ci.yml) (`UV_NO_EDITABLE: "1"`, `UV_MALWARE_CHECK=1 uv sync --all-groups --locked`, `mise run all`, PR `uv.lock` `uv audit --locked`, and clean `git status --porcelain`).
- When `cd.yml` calls `ci.yml` via `workflow_call`, give `ci.yml` a literal `ci-...` concurrency prefix and `cancel-in-progress: ${{ github.ref != 'refs/heads/main' && !startsWith(github.ref, 'refs/tags/') }}` so it never collides with `cd-` on tags.

### 2. Add scheduled security scans

- Copy [security.yml](templates/security.yml) for weekly full-history `betterleaks git`, `uv audit --locked`, and `jactionlint --online=strict` inline (keeping `mise.toml` free of CI-only tasks); on `fmind/*` repos, swap `jdx/mise-action` for `fmind/.github/actions/setup-mise@<sha> # v2.1.0` (`tools: uv betterleaks jactionlint shellcheck`, `cache: false`).
- Add Trivy inline in `security.yml` ([trivy](../../../code-security/references/trivy/GUIDE.md)) for containers, IaC, or non-`uv` locks, replacing `uv audit` and the `uv` pin on non-Python repos (such as OpenTofu).
- For optional PR commit-range secret scans, run `betterleaks git` on `pull_request` with `fetch-depth: 0` (pass `--config .betterleaks.toml` only for narrow commit-scoped rules without directory skips).

```bash
# optional PR commit-range secret check:
betterleaks git --redact=100 --verbose --no-banner --log-opts="${BASE_SHA}..${HEAD_SHA}"
```

### 3. Add optional CD

- Follow [PyPI, OCI & Pages CD](references/cd.md) and copy the target template ([cd-pypi.yml](templates/cd-pypi.yml), [cd-container.yml](templates/cd-container.yml) plus [image-platforms.py](templates/image-platforms.py), or [cd-pages.yml](templates/cd-pages.yml)) to `.github/workflows/cd.yml`.

### 4. Wire linting and Dependabot

- Copy [jactionlint.yaml](../../templates/jactionlint.yaml) and [dependabot.yml](../../templates/dependabot.yml), pin `jactionlint` and `shellcheck`, and run `jactionlint` in `check` ([jactionlint](../jactionlint.md)).
- Call local composite actions via `uses: $/.github/actions/<name>` on runners `>=2.336.0` (else `./` with `# jactionlint ignore=self-repository`) and set `directories: ["/", "/.github/actions/**/*"]` ([dependabot](../dependabot.md)).

### 5. Verify workflows

- Run `mise run all` ([dirty-tree rule](../../../mise/SKILL.md#gotchas)), and run risk-gated security review ([subagent](../../../subagent/SKILL.md)) on workflow or OIDC changes.

## Principles

### Execution and privilege

- **Simple steps**: Keep each `run:` step to one short `mise run <task>` or checked script (avoid inline YAML shell blobs outside minimal `$GITHUB_OUTPUT`/`$GITHUB_STEP_SUMMARY` plumbing).
- **Locked installs and least privilege**: Pass `install_args: --locked` on `jdx/mise-action` (`cache: true` in CI, `cache: false` in deploy/weekly scans) or `fmind/.github/actions/setup-mise@<sha>` on `fmind/*`, set top-level `permissions: {}` with minimal job scopes, `MISE_LOCKED: "1"`, `UV_LOCKED: "1"`, and `UV_NO_EDITABLE: "1"`, and avoid bare `uvx`.
- **Libraries (opt-in)**: Keep CLIs and apps on `mise run all` in [ci.yml](templates/ci.yml), adding optional `compat` (`requires-python` floor) and `lowest` (`UV_LOCKED=0 UV_MALWARE_CHECK=1 uv run --isolated --preview-features malware-check --no-build --resolution lowest-direct --no-dev --with pytest ... pytest -q`) jobs on published libraries.

### Pinning and upgrades

- **Pin actions immutably**: Standardize on `<owner>/<repo>@<sha> # vX.Y.Z` (`jactionlint` enforces full SHAs and version comments).
- **Split upgrade ownership**: Dependabot refreshes Actions monthly (7-day cooldown) and patches lockfile CVEs, while [upgrade-tools](../../../mise/references/upgrade-tools/GUIDE.md) owns planned upgrades.

## Gotchas

### Workflow security

- **Injection and full-history scans**: Bind `${{ ... }}` via `env:` ([jactionlint](../jactionlint.md)), and keep `fetch-depth: 0` secret scans in scheduled `security.yml` with `timeout-minutes`.
- **AI inputs and untrusted PRs**: Since `env:` never stops prompt injection, default to read-only jobs, withhold secrets and `id-token: write` on untrusted PRs, audit write sinks, and prove findings locally ([code-security](../../../code-security/references/code-review/GUIDE.md)).
- **Tag-calling composite actions**: Under `sha_pinning_required`, nested `@v*` actions fail, so call the CLI directly.

### Agentic workflows

- **Pin `gh-aw` supply chain**: Pin `gh extension install github/gh-aw --pin <tag>` and review `.github/workflows/*.lock.yml` as supply-chain artifacts (narrow `jactionlint` ignores to locks).
- **Bound `gh-aw` authority**: Start with `staged: true`, `max-turns`, and credit caps, and require authority before `gh aw run`, unstaged safe outputs, `--push`, or `--auto-merge-prs` ([gh-aw](https://github.com/github/gh-aw)).

## Documentation

- [PyPI, OCI & Pages CD](references/cd.md)
- [GitHub Actions](https://docs.github.com/actions)
- [Trusted Publishers](https://docs.pypi.org/trusted-publishers/)
- [gh-action-pypi-publish](https://github.com/pypa/gh-action-pypi-publish)
- [build-push-action](https://github.com/docker/build-push-action)
- Companion skills: [python/foundation](../../../python/references/foundation/GUIDE.md), [jactionlint](../jactionlint.md), [trivy](../../../code-security/references/trivy/GUIDE.md), [containerize](../../../infra/references/containerize/GUIDE.md).
