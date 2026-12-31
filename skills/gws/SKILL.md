---
name: gws
description: "Read/search/export/upload Google Workspace (Gmail, Drive, Docs, Slides, Sheets, Calendar, Chat) via gws. Use write to author."
---

# Google Workspace CLI

Read, search, export, upload, and administer Drive, Docs, Slides, Sheets, Gmail, Calendar, and Chat via `gws`.

Use [write](../write/SKILL.md) to draft and build finished Workspace deliverables.

## Workflow

### 1. Verify active profile

- Inspect `gws auth status` without printing secrets.
- Isolate profiles via `GOOGLE_WORKSPACE_CLI_CONFIG_DIR` because `GOOGLE_WORKSPACE_CLI_TOKEN` and `GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE` override stored logins.
- Resolve repo `mise.toml` `GOOGLE_WORKSPACE_CLI_CONFIG_DIR` before entering a `.env`-free temp dir (because `gws` auto-loads ancestor `.env` files, and `cd /tmp/...` drops directory-scoped `mise` env), then confirm `user` inside that same temp dir before writing.

```bash
gws_cfg="${GOOGLE_WORKSPACE_CLI_CONFIG_DIR:-$(mise env --json 2>/dev/null | jq -r '.GOOGLE_WORKSPACE_CLI_CONFIG_DIR // empty')}"
[ -n "$gws_cfg" ] && export GOOGLE_WORKSPACE_CLI_CONFIG_DIR="$gws_cfg"
gws auth status
```

### 2. Inspect schema and run bounded reads

- Use `--help` and unexpanded `gws schema` per [cli-and-requests](references/cli-and-requests.md), which also documents the bundled PEP 723 helper scripts.
- Constrain filters, date windows, and `fields` in `--params`, adding `--page-all --page-limit <n>` only when needed and retaining `nextPageToken` and `incompleteSearch`.

```bash
gws schema <service.resource.method>
gws drive files list --params '{"pageSize":10,"q":"trashed = false","fields":"nextPageToken,incompleteSearch,files(id,name,mimeType)"}' --format json
```

### 3. Select the service path, dry-run, and gate writes

- Follow [services](references/services.md) or [chat](references/chat.md), separate `--params` from `--json`, inspect `--dry-run`, and read back mutations.
- Keep mutations minimal and idempotent via `requestId` or read-before-write.
- Draft Gmail via [write/mail](../write/references/mail.md) (never send), and ask before posting Chat messages, destructive writes, permission changes, or scope grants ([authentication](../workstation/references/authentication.md)).

## Task guides

<!-- guides:start -->

- [chat](references/chat.md): Format Google Chat markup modes, check payloads, send thread replies, and verify messages.
- [cli-and-requests](references/cli-and-requests.md): Use bundled gws helper scripts, build file-based requests, and recover from failures.
- [services](references/services.md): Query, export, and paginate Drive, Docs, Sheets, Gmail, Calendar, and Slides content.

<!-- guides:end -->

## Documentation

- [write](../write/SKILL.md)
- [agent-harnesses/mcp-setup](../agent-harnesses/references/mcp-setup.md)
- [agent-harnesses/vendor-skills](../agent-harnesses/references/vendor-skills.md)
