---
name: repository
description: "Set GitHub repo description, homepage, topics, merge policy, and security settings."
---

# GitHub Repository

Set repository description, homepage, and topics via `gh` per [github](../../SKILL.md).

Run the [settings baseline](references/settings-baseline.md) only for new solo-maintained repos or explicit settings passes, never on metadata-only requests.

## Workflow

### 1. Apply metadata and topics

- Derive a single-line `<140`-char description, canonical homepage URL, and `3` to `6` lowercase `[a-z0-9-]` topics (`<=50` chars) from the manifest and `README.md`.
- Replace topics declaratively via `PUT repos/$repository/topics` so removals never rely on fragile shell loops.

```bash
repository="$(gh repo view --json nameWithOwner | jq -er .nameWithOwner)"
gh repo edit "$repository" --description "<description>" --homepage "<homepage-url>"
jq -nc '{names: ["tag1", "tag2", "tag3"]}' | gh api --method PUT "repos/$repository/topics" --input -
```

### 2. Verify live metadata

- Re-read `gh repo view --json nameWithOwner,visibility,description,homepageUrl,repositoryTopics` to confirm changes.
- Run [settings-baseline.md](references/settings-baseline.md) only when requested.

## Gotchas

- **Description bounds**: Keep descriptions single-line and under 140 chars, and never pass `--visibility` unasked.

## Documentation

- [gh repo edit manual](https://cli.github.com/manual/gh_repo_edit)
- [bootstrap](../bootstrap.md)
- [pull-request](../pull-request.md)
- [project-license](../project-license/GUIDE.md)
