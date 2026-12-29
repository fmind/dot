---
name: gws
description: "Read/search/export/upload Google Workspace (Gmail, Drive, Docs, Slides, Sheets, Calendar, Chat) via gws. Use write to author."
---

# Google Workspace CLI

Read, search, export, upload, and administer Drive, Docs, Slides, Sheets, Gmail, Calendar, and Chat via `gws`.

Use [write/draft](../write/references/draft.md) for wireframes and [write](../write/SKILL.md) for finished deliverables.

## Workflow

### 1. Verify active profile

- Inspect `gws auth status` without printing secrets.
- Isolate profiles via `GOOGLE_WORKSPACE_CLI_CONFIG_DIR` because `GOOGLE_WORKSPACE_CLI_TOKEN` and `GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE` override stored logins.
- Run `gws` from a `.env`-free temp dir because it auto-loads ancestor `.env` files, and confirm `user` before writing.

```bash
gws auth status
```

### 2. Inspect schema and run bounded reads

- Use `--help` and unexpanded `gws schema` per [cli-and-requests](references/cli-and-requests.md), which also documents all four `dot tool gws` helpers.
- Constrain filters, date windows, and `fields` in `--params`, adding `--page-all --page-limit <n>` only when needed and retaining `nextPageToken` and `incompleteSearch`.

```bash
gws schema <service.resource.method>
gws drive files list --params '{"pageSize":10,"q":"trashed = false","fields":"nextPageToken,incompleteSearch,files(id,name,mimeType)"}' --format json
```

### 3. Select the service path, dry-run, and gate writes

- Follow [services](references/services.md) or [chat](references/chat.md), separate `--params` from `--json`, inspect `--dry-run`, and read back mutations.
- Keep mutations minimal and idempotent via `requestId` or read-before-write.
- Ask before sending mail or Chat messages, destructive writes, permission changes, or scope grants ([authentication](../dot-cli/references/authentication.md)).

## Task guides

<!-- guides:start -->

- [chat](references/chat.md): Google Chat markup modes, payload checks, thread replies, and verification.
- [cli-and-requests](references/cli-and-requests.md): Local dot tool gws helpers, file-based request construction, and failure recovery.
- [services](references/services.md): Drive, Docs, Sheets, Gmail, Calendar, and Slides content recipes and pagination.

<!-- guides:end -->

## Documentation

- [write](../write/SKILL.md)
- [cloud-ops/saas-ops](../cloud-ops/references/saas-ops.md#atlassian)
- [mcp-setup](../agent-harnesses/references/mcp-setup.md)
- [vendor-skills](../agent-harnesses/references/vendor-skills.md)
