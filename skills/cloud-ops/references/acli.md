---
name: acli
description: "Search, update Jira and Confluence with acli."
---

# Atlassian CLI

Operate Jira and Confluence Cloud via `acli`.

Atlassian ships no `acli` skill, so this connector owns auth, bounded reads, and write authority.

Atlassian is transitioning toward Teamwork Graph CLI (`twg`), so treat `acli` as legacy-watch before migrating automation.

## Workflow

### 1. Resolve the account

- Manage OAuth via `acli auth status`, `login`, and `switch`.
- Manage per-service API tokens via `acli jira auth` and `acli confluence auth`.
- Always pipe tokens on stdin, never in argv.

```bash
acli jira auth login --site <site>.atlassian.net --email <email> --token < token.txt
acli confluence auth login --site <site>.atlassian.net --email <email> --token < token.txt
```

### 2. Bound every read and expand selectively

- Pass JQL limits, explicit `--fields`, and `--json` on every search.
- Fetch `description` or `comment` only when needed.
- Treat results hitting `--limit` as partial until you check `--count`, tighten JQL, or pass `--paginate`.

```bash
acli jira workitem search --jql 'project = TEAM AND status != Done' --fields key,summary,status --limit 50 --json
acli jira workitem view TEAM-123 --fields summary,status --json
acli confluence page view --id <page-id> --body-format storage --json
```

### 3. Write cleanly with authority

- Reuse user authority for the target scope, and ask when missing.
- Shape copy per [humanize](../../humanize/SKILL.md) with plain English first and technical items in a bottom table or [ADF panels](../../humanize/references/primitives.md#channel-primitives).
- Scan outbound text with Betterleaks before posting.
- Pass plain text or ADF JSON via `--description-file` and `--body-file`.
- Reserve `--generate-json` and `--from-json` for multi-field workitems, and use `--edit-last` to update the latest comment.

```bash
betterleaks stdin --redact --no-banner < comment.txt
acli jira workitem create --project TEAM --type Task --summary "<summary>" --description-file description.txt --json
acli jira workitem transition --key TEAM-123 --status "In Progress"
acli jira workitem comment create --key TEAM-123 --body-file comment.txt
```

### 4. Verify by reading back

- Read back every write with `comment` included in `--fields` because omitting it hides posted comments.

```bash
acli jira workitem view TEAM-123 --fields summary,status,description,comment --json
```

## Gotchas

- **Bulk flags hit every match**: `--jql` and `--filter` on `transition`, `edit`, or `comment` mutate all matches, and `--yes` skips prompts without granting authority.
- **Confluence pages are read-only in `acli`**: There is no Confluence search and `confluence page` supports only `view`, so use Rovo MCP under the same authority to search or edit pages.
- **Rovo Dev and MCP**: `acli rovodev` reads `~/.agents/skills`, and `atlassian/atlassian-mcp-server` configures via [mcp-setup](../../agent-harnesses/references/mcp-setup.md) (`--list` before any write tool).

## Documentation

- [acli reference](https://developer.atlassian.com/cloud/acli/reference/commands/)
- [acli changelog](https://developer.atlassian.com/cloud/acli/changelog/)
- [github/issues](../../github/references/issues/GUIDE.md)
- [gws](../../gws/SKILL.md)
- [mcp-setup](../../agent-harnesses/references/mcp-setup.md)
