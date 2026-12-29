---
name: issues
description: "Plan, draft, deduplicate, update, link, and close GitHub issues."
---

# GitHub Issues

Plan, read, and update GitHub issues from verified repo and remote state via [gh](../SKILL.md).

Stay read-only until creation is authorized, and never leak private paths, credentials, customer data, or internal details into public repos.

## Workflow

### 1. Resolve repo and check duplicates

- Confirm `OWNER/REPO` via `gh repo view --json nameWithOwner,visibility`, never inferring from a similarly named checkout.
- Fetch existing issues (and comments when decisions depend on them), running bounded lexical search plus at least one hybrid search page before declaring no duplicate.

```bash
gh issue view <number> -R <owner>/<repo> --json number,title,body,state,stateReason,labels,assignees,milestone,url
gh issue list -R <owner>/<repo> --state all --search '<distinct terms>' --limit 20 --json number,title,state,url
gh search issues '<problem in plain words>' -R <owner>/<repo> --search-type hybrid --limit 20 --json number,title,state,url
```

### 2. Deduplicate or draft backlog sets

- Update an existing issue sharing the same outcome, retaining repro, acceptance criteria, edges, decisions, and proof while dropping stale logs.
- Shape complex feature issues or PRDs with [spec](../../docs/references/spec/GUIDE.md#standalone-prds--feature-briefs), and verify partial scans with [smoke](../../engineering/references/smoke.md) first.
- Map open and closed candidates plus `blockedBy`/`blocking` by root cause, tag `verified-finding` or `trend-opportunity`, and drop unverified claims or churn.
- Give each draft a stable local ID, area/priority/effort labels, and acyclic dependency edges.
- Include six sections: **Problem**, **Proposal**, **Acceptance criteria** (`- [ ]`), **Evidence and references**, **Boundaries**, and **Validation**.
- Rank drafts by impact and urgency and stop for approval unless creation is authorized.

### 3. Apply via `--body-file` and read back

- Follow the [scan, `--body-file`, and read-back](../SKILL.md#4-write-from-files-scan-and-read-back) loop with a plain summary, `- [ ]` checklists, and a compact bottom technical table.
- Refresh issues and labels before writing, create nodes before dependency edges, retry only missing steps, and report live URLs.

```bash
gh issue create -R <owner>/<repo> --title '<title>' --body-file body.md --blocked-by <prerequisite>
gh issue edit <number> -R <owner>/<repo> --body-file body.md
```

## Dependency edges

- Inspect existing edges first (`blockedBy` and `blocking` return `{nodes, totalCount}` objects, not flat lists), skip existing edges, then verify both sides.

```bash
gh issue view <number> -R <owner>/<repo> --json blockedBy,blocking
gh issue edit <blocked> -R <owner>/<repo> --add-blocked-by <prerequisite>
```

## Gotchas

- **Green is not closed**: Confirm acceptance criteria and the requested delivery boundary before running `gh issue close`.
- **Touch coordination fields only when asked**: Change assignees, milestones, projects, or comment pings only on explicit request.
