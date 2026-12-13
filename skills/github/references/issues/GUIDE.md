---
name: issues
description: "Plan, draft, deduplicate, update, link, and close GitHub issues."
---

# GitHub Issues

Plan, read, and update GitHub issues from verified repo and remote state via [gh](../../SKILL.md).

## Workflow

### 1. Confirm target repository

- Resolve `OWNER/REPO` from the URL or `gh repo view`, and never infer it from a similarly named checkout.

```bash
gh repo view --json nameWithOwner,visibility
```

### 2. Refresh remote state and check duplicates

- Fetch existing issues and run both lexical and hybrid search before creating anything.
- Fetch comments when decisions, acceptance criteria, or replies depend on them.
- Narrow or paginate capped lexical searches and run at least one hybrid search page before declaring no duplicate exists.

```bash
gh issue view <number> -R <owner>/<repo> --json number,title,body,state,stateReason,labels,assignees,milestone,url
gh issue list -R <owner>/<repo> --state all --search '<distinct terms>' --limit 20 --json number,title,state,url
gh search issues '<problem in plain words>' -R <owner>/<repo> --search-type hybrid --limit 20 --json number,title,state,url
```

### 3. Deduplicate or draft multi-issue sets

- Update an existing issue sharing the same outcome, retaining reproduction, acceptance criteria, dependencies, decisions, and proof while dropping stale logs and duplicate checklists.
- For multiple findings or dependencies, follow the [backlog workflow](references/backlog.md), present drafts, and stop unless creation is authorized.
- For complex feature issues or PRDs, shape scope and metrics with [spec-prd](../../../docs/references/spec-prd.md).

### 4. Draft simple bodies and apply via `--body-file`

- Shape copy per [humanize](../../../humanize/SKILL.md) with a plain summary first, native `- [ ]` acceptance checklists, and a compact bottom technical table instead of prose backtick walls.
- Scan outbound text for secrets before creating or editing the issue.

```bash
betterleaks stdin --redact < body.md
gh issue create -R <owner>/<repo> --title '<title>' --body-file body.md
# or update an existing issue:
gh issue edit <number> -R <owner>/<repo> --body-file body.md
```

### 5. Read back and verify

- Re-read the issue via `gh issue view --json ...`, confirm changed fields, and report the live URL.

## Gotchas

- **Green is not closed**: Confirm acceptance criteria and the requested delivery boundary before running `gh issue close`.
- **Touch coordination fields only when asked**: Change assignees, milestones, projects, or comment pings only on explicit request.

## Documentation

- [gh issue manual](https://cli.github.com/manual/gh_issue)
- [GitHub CLI releases](https://github.com/cli/cli/releases)
- Upstream MCP-based skill: `github/awesome-copilot` (`github-issues`), subject to [vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md)
- Companion skills: [full-review](../../../full-review/SKILL.md), [pull-request](../pull-request.md).
