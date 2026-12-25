---
name: gws
description: "Read/search/export/upload Google Workspace (Gmail, Drive, Docs, Slides, Sheets, Calendar, Chat) via gws. Use write to author."
---

# Google Workspace CLI

Read, search, export, upload, and administer Drive, Docs, Slides, Sheets, Gmail, Calendar, and Chat via `gws`.

Use [write/draft](../write/references/draft.md) for wireframes, [write](../write/SKILL.md) for finished deliverables, and connected apps only when native document context requires them.

## Workflow

### 1. Verify active profile

- Inspect `gws auth status` without printing secrets.
- Isolate profiles with `GOOGLE_WORKSPACE_CLI_CONFIG_DIR` because `GOOGLE_WORKSPACE_CLI_TOKEN` and `GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE` override stored logins.
- Run `gws` from a `.env`-free temp directory because it auto-loads ancestor `.env` files.
- Confirm `user` before writing (`dot tool gws drive-upload` and `dot tool gws mail-draft` isolate `gws` automatically).

```bash
gws auth status
```

### 2. Inspect schema and start with bounded reads

- Use `--help` and unexpanded `gws schema` per [CLI details and helpers](references/cli-and-requests.md).
- Constrain filters, date windows, and `fields` in `--params`, adding `--page-all --page-limit <n>` only when needed and retaining `nextPageToken` and `incompleteSearch`.

```bash
gws schema <service.resource.method>
gws drive files list --params '{"pageSize":10,"q":"trashed = false","fields":"nextPageToken,incompleteSearch,files(id,name,mimeType)"}' --format json
```

### 3. Select the service path and dry-run writes

- Follow [service recipes](references/services.md) (or [Chat](references/chat.md)) and matching `+helper` commands.
- Separate `--params` from `--json` per [file-based requests](references/cli-and-requests.md), inspect `--dry-run`, and verify mutations by reading back.

### 4. Gate consequential writes

- Reuse authority for requested edits, keeping mutations minimal and idempotent via `requestId` or read-before-write.
- Ask before sending mail or Chat messages, destructive writes, permission changes, or scope grants ([dot-cli authentication](../dot-cli/references/authentication.md)).

## Task guides

<!-- guides:start -->

- [chat](references/chat.md): Google Chat markup modes, payload checks, thread replies, and verification.
- [cli-and-requests](references/cli-and-requests.md): Local dot tool gws helpers, file-based request construction, and failure recovery.
- [services](references/services.md): Drive, Docs, Sheets, Gmail, Calendar, and Slides content recipes and pagination.

<!-- guides:end -->

## Official Skills

- Audit upstream [googleworkspace/cli skills](https://github.com/googleworkspace/cli/tree/main/skills) before installing under [vendor-skill policy](../agent-harnesses/references/vendor-skills.md).

## Documentation

- [Google Workspace CLI](https://github.com/googleworkspace/cli)
- [Workspace API reference](https://developers.google.com/workspace)
- [acli](../cloud-ops/references/acli.md)
- [mcp-setup](../agent-harnesses/references/mcp-setup.md)
