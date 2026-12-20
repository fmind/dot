---
name: acli
description: "Search, update Jira and Confluence with acli."
---

# Atlassian CLI

Operate Jira and Confluence Cloud via `acli`. Atlassian ships no `acli` skill, so this connector owns auth, bounded reads, and write authority. Note: Atlassian is transitioning toward Teamwork Graph CLI (`twg`); treat `acli` as legacy-watch and verify before migrating automation.

## Workflow

### 1. Resolve the account

- Manage OAuth via `acli auth status`, `login`, and `switch`, and per-service API tokens via `acli jira auth` and `acli confluence auth`.
- Always pipe tokens on stdin, never in argv.

```bash
acli jira auth login --site <site>.atlassian.net --email <email> --token < token.txt
acli confluence auth login --site <site>.atlassian.net --email <email> --token < token.txt
```

### 2. Bound every read and expand selectively

- Pass JQL limits, explicit `--fields`, and `--json` on every search.
- Fetch `description` or `comment` only when needed, and treat results hitting `--limit` as partial (check `--count`, then tighten JQL or pass `--paginate` before claiming completeness).

```bash
acli jira workitem search --jql 'project = TEAM AND status != Done' --fields key,summary,status --limit 50 --json
acli jira workitem view TEAM-123 --fields summary,status --json
acli confluence page view --id <page-id> --body-format storage --json
```

### 3. Write cleanly with authority

- Reuse user authority for the target scope (ask when missing), shape copy per [humanize](../../humanize/SKILL.md) (plain English first, technical items in a compact bottom table or native [ADF panels](../../humanize/references/primitives.md#channel-primitives)), and scan outbound text with `betterleaks stdin --redact --no-banner` before posting.
- In `acli 1.3.41+`, `--description-file` and `--body-file` accept plain text or ADF JSON (reserve `--generate-json` / `--from-json` for multi-field workitems, and use `--edit-last` to update the latest comment).

```bash
acli jira workitem create --project TEAM --type Task --summary "<summary>" --description-file description.txt --json
acli jira workitem transition --key TEAM-123 --status "In Progress"
acli jira workitem comment create --key TEAM-123 --body-file comment.txt
```

### 4. Verify by reading back

- Run `view --fields summary,status,description,comment --json` after every write (omitting `comment` from `--fields` hides posted comments) and confirm the updated fields.

## Gotchas

- **Bulk flags hit every match**: `--jql` and `--filter` on `transition`, `edit`, or `comment` mutate all matches, and `--yes` skips prompts without granting authority.
- **Confluence pages are read-only in `acli`**: There is no Confluence search, and `confluence page` supports only `view` (blogs and spaces support create), so use Rovo MCP under the same authority to search or edit pages.
- **Rovo Dev and MCP**: `acli rovodev` reads `~/.agents/skills`, and `atlassian/atlassian-mcp-server` configures via [mcp-setup](../../agent-harnesses/references/mcp-setup.md) (`--list` before any write tool).

## Documentation

- [acli reference](https://developer.atlassian.com/cloud/acli/reference/commands/)
- [acli changelog](https://developer.atlassian.com/cloud/acli/changelog/)
- Companion skills: [issues](../../github/references/issues/GUIDE.md) (same authority rules for GitHub), [gws](../../gws/SKILL.md) (Google Workspace), [mcp-setup](../../agent-harnesses/references/mcp-setup.md).
