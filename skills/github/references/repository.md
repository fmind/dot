---
name: repository
description: "Set GitHub repo description, homepage, topics, and repository settings."
---

# GitHub Repository

Set repository metadata, topics, and settings via `gh` per [github](../SKILL.md).

## Metadata and topics

- Derive a single-line `<140`-char description, canonical homepage URL, and `3` to `6` lowercase `[a-z0-9-]` topics (`<=50` chars) from the manifest and `README.md`.
- Replace topics declaratively via `PUT`, never pass `--visibility` unasked, and re-read live repo metadata with `gh repo view`.

```bash
repository="$(gh repo view --json nameWithOwner | jq -er .nameWithOwner)"
gh repo edit "$repository" --description "<description>" --homepage "<homepage-url>"
jq -nc '{names: ["tag1", "tag2", "tag3"]}' | gh api --method PUT "repos/$repository/topics" --input -
```

## Security & merge defaults

- Prefer squash-only merges, Dependabot alerts and security updates ([dependabot](dependabot.md)), and SHA-pinned read-only Actions.
- Protect the default branch and `v*` release tags, and enable immutable releases.
- For multi-repo governance across personal or org repos, manage settings, rulesets, and environments declaratively with **OpenTofu** (`integrations/github`).

## Gotchas

- **Immutable releases & envs**: Upload assets before publishing, because immutable releases freeze tags and assets on publication.
- **Plan-gated features**: Features unavailable on private plans return HTTP `403` and should be reported rather than forced.
- **Owner-level `.github` defaults**: Public `<owner>/.github` covers community health files (`SECURITY.md`, code of conduct) for all public repos.
- **Inactive collaborators**: Remove inactive collaborators instead of downgrading to `pull` (returns HTTP `422` on personal repos).
