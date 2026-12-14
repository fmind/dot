---
name: code-review
description: "Assess code and repository security, and verify findings and repairs."
---

# Code and Repository Security Review

Audit code and delivery controls in a `uv`-managed Python project while preserving intentional agent and admin autonomy (reviews never authorize config mutations).

## Workflow

### 1. Trace and verify controls

- Name the asset, legitimate operation, and attacker capability, then trace entry points, callers, config, and error, retry, and cache paths rather than trusting names, types, or prompts.
- Verify derived-path writes and deletes resolve strictly inside (never equal to) an allowlisted root with ownership proof beyond a marker file, and enforce [ssrf-egress.md](references/ssrf-egress.md) at connect time on untrusted URLs and redirects.
- Prove claims (`confirmed`, `refuted`, `unresolved`) via reproducer or isolated trace, fix shared boundaries with a failing-first regression test, and hunt variants via ripgrep or ast-grep.

### 2. Scan leaks and eliminate plaintext secrets

- Run working-tree and full-history scans per [betterleaks](../betterleaks.md), treating confirmed leaks as incidents and rotating only within authorized scope.
- Inject runtime secrets via secret manager (Secret Manager on Cloud Run), scoped launchers (`with-secret`, limiting child `os.environ` inheritance), or encrypted stores.
- Never shell out to `/usr/bin/security -w` on third-party macOS Keychain items (partition ACLs block it and pop modal prompts), using the CLI's token subcommand, process-scoped env tokens, or `0600` files instead.

### 3. Audit locks, installed tools, and new packages

- Audit project lockfiles and PEP 723 scripts (`uv lock --script <file>` first), triaging per [uv](../../../python/references/foundation/GUIDE.md#uv), and audit installed `npm:`/`pypi:` graphs in place via [installed-tools.md](references/installed-tools.md).
- Vet new packages for install hooks, model loaders, runtime downloads, and publisher provenance, enabling `UV_MALWARE_CHECK=1` with `--preview-features malware-check` on dependency-mutating commands (`uv add`, `uv sync --locked`, upgrades) to query `api.osv.dev` and fail closed offline, plus opt-in `no-build` / `exclude-newer` hardening per [Python foundation](../../../python/references/foundation/GUIDE.md#uv).

```bash
uv audit --locked # add --preview-features audit-command if pyproject.toml omits [tool.uv] preview-features
# JSON output: uv audit --preview-features audit-command,json-output --output-format json --locked
# PEP 723 script:
uv audit --preview-features audit-command --script <file> --locked
```

### 4. Scan IaC, deps, SAST, and licenses

- Rely on Ruff `S*` ([Python foundation](../../../python/references/foundation/GUIDE.md)), `uv audit --locked` (weekly `security.yml`), and `jactionlint` (`check`) as the fast baseline on pure `uv` Python repos.
- Add Trivy inline in `security.yml` ([trivy](../trivy/GUIDE.md)) only when containers, IaC, or non-`uv` ecosystems exist, and layer local taint SAST via [opengrep](../opengrep.md) (custom `.opengrep/rules/`) or [sonarqube](../sonarqube.md) when SonarQube gates the repo.
- State enabled scanners and fix or justify `HIGH` and `CRITICAL` findings (plus `MEDIUM` IaC and license hits).

### 5. Audit CI, containers, cloud, and AI boundaries

- Pass `jactionlint` in `check` ([jactionlint](../../../github/references/jactionlint.md): least privilege, SHA pins, no template injection, `persist-credentials: false`) and enforce locked CI Python runs (`UV_LOCKED: "1"`, no bare `uvx`) per [ci-cd](../../../github/references/ci-cd/GUIDE.md#principles).
- Enable hybrid [dependabot](../../../github/references/dependabot.md) (monthly Actions pin bumps with 7-day cooldown, security-only `uv.lock`), opting into CodeQL ([codeql.yml](../../templates/codeql.yml)) and weekly [OpenSSF Scorecard](https://securityscorecards.dev) (`scorecard --repo=github.com/<owner>/<repo> --format=json` for ad-hoc audits) on public or GHAS-licensed repos.
- Build non-root images ([containerize](../../../infra/references/containerize/GUIDE.md)), scan/SBOM/sign/attest digests ([cosign](../../../infra/references/docker/references/cosign.md)), enforce private services, split deployer/runtime SAs, and keyless CI ([cloud-run](../../../gcloud/references/cloud-run/GUIDE.md), [opentofu](../../../infra/references/opentofu/GUIDE.md)), and apply [threat-model](../threat-model.md) and [ai-red-team](../ai-red-team/GUIDE.md) on auth, PII, agent tools, retrieval, or public surfaces.

## Gate & Report

### Automated gates

- **Local static gate**: `mise run check` runs offline static checks (`betterleaks`, `jactionlint`, Ruff, `ty`, locks).
- **Scheduled and CD gates**: Scheduled `security.yml` ([github/ci-cd](../../../github/references/ci-cd/GUIDE.md)) runs `betterleaks git`, `uv audit --locked` (plus optional `trivy`), and `jactionlint --online=strict`, while CD scans built images before promotion.

### Reporting discipline

- **Bound every claim**: Report exact revision, `path:line`, actor and preconditions, input-to-operation trace, reproduction, lockfile, digest, or workflow scope, and minimal fix ([full-review](../../../full-review/SKILL.md) owns severity).
- **Surface coverage gaps**: Missing tools, DBs, or locks are coverage gaps, and suppressions are not fixes.

## Documentation

- [OpenSSF Scorecard](https://securityscorecards.dev)
- Method ideas adapted from [Trail of Bits skills at `2be6433`](https://github.com/trailofbits/skills/tree/2be6433b39e009cd2b6fd3be1895f6b1faa5af9a) (CC-BY-SA-4.0, no text copied)
- Companion skills: [skill-security-review](../skill-security-review/GUIDE.md).
