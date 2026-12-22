---
name: repository
description: "Set GitHub repo description, homepage, topics, merge policy, and security settings."
---

# GitHub Repository

Set repository description, homepage, and topics via `gh repo edit` per [github](../../SKILL.md).

Run the [settings baseline](references/settings-baseline.md) only for new solo-maintained repos or explicit settings passes, never on metadata-only requests.

## Workflow

### 1. Check repo state and apply metadata

- Derive a single-line `<140`-char description, canonical homepage URL, and `3` to `6` lowercase `[a-z0-9-]` topics (`<=50` chars) from the repository manifest (such as `go.mod` or `pyproject.toml`) and `README.md`.

```bash
state="$(gh repo view --json nameWithOwner,visibility,description,homepageUrl,repositoryTopics)"
repository="$(jq -r .nameWithOwner <<<"$state")"
desired_topics=(tag1 tag2 tag3)
args=(--description "<description>" --homepage "<homepage-url>")
for topic in "${desired_topics[@]}"; do args+=(--add-topic "$topic"); done
while IFS= read -r topic; do
  [[ " ${desired_topics[*]} " == *" $topic "* ]] || args+=(--remove-topic "$topic")
done < <(jq -r '(.repositoryTopics // [])[].name' <<<"$state")
gh repo edit "$repository" "${args[@]}"
```

### 2. Verify live metadata

- Re-read the same `gh repo view --json ...` fields to confirm the update took effect.

### 3. Apply settings baseline when requested

- Run [settings-baseline.md](references/settings-baseline.md) (`--disable` sidebar features, squash merges, rulesets, Actions, Dependabot, and secret scanning) only when requested.

## Gotchas

- **Keep descriptions single-line and under 140 chars**: Avoid UI truncation, and never pass `--visibility` unasked.

## Documentation

- [gh repo edit manual](https://cli.github.com/manual/gh_repo_edit)
- [GitHub CLI releases](https://github.com/cli/cli/releases)
- [pull-request](../pull-request.md)
- [project-license](../project-license/GUIDE.md)
- [bootstrap](../bootstrap.md)
