---
name: release
description: "Prepare, publish when requested, or verify versioned releases."
---

# Release

Prepare, publish, or verify versioned releases using Conventional Commits, curated changelogs or signed tag notes, and GitHub release attestations.

Prefer the repository's own release task when present.

## Workflow

### 1. Select mode and record candidate metadata

- Determine whether the task is preparation, authorized publication, or read-only verification.
- Record the repository, candidate SHA, target version, and release owner (CLI vs CI workflow).

### 2. Prepare the release candidate

- Verify a clean candidate and absent target tag.
- Run the full quality gate and follow [publish.md](references/publish.md).

### 3. Publish only on explicit request

- Use one release owner and never run manual `gh release create` against a tag-triggered release workflow.

### 4. Verify published state

- Reconcile the peeled tag SHA, exact-commit CI/CD, release state, and asset checksums or attestations per [verify.md](references/verify.md).

### 5. Report evidence

- Report the release URL, version, commit SHA, verified artifacts, and any unproven boundary (local gate vs remote release vs deploy).

## Gotchas

### Tag and version integrity

- **Published tags are immutable**: Never move a published tag or overwrite assets to mask a failed check.
- **Keep `vX.Y.Z` tags and check static versions**: Retain the `v` prefix and bump non-VCS version constants alongside the release commit.

### Candidate and audit boundaries

- **Qualify the exact candidate**: Preserve unrelated dirty edits and gate the materialized release commit rather than an earlier `HEAD`.
- **Verification is read-only**: Auditing a release grants zero authority to retag or re-upload.

## Documentation

- [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
- [gh release manual](https://cli.github.com/manual/gh_release)
- [GitHub release integrity](https://docs.github.com/en/code-security/how-tos/secure-your-supply-chain/secure-your-dependencies/verify-release-integrity)
- Companion skills: [commit messages](../../SKILL.md#commit-messages), [pull-request](../../../github/references/pull-request.md), [mise](../../../mise/SKILL.md).
