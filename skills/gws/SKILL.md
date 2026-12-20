---
name: gws
description: "Read/search/export/upload Google Workspace (Gmail, Drive, Docs, Slides, Sheets, Calendar, Chat) via gws. Use write to author."
---

# Google Workspace CLI

Read, search, export, upload, and administer Drive, Docs, Slides, Sheets, Gmail, Calendar, and Chat via `gws` (community CLI retained for multi-profile `GOOGLE_WORKSPACE_CLI_CONFIG_DIR` and deterministic scripts; Google's official `@googleworkspace/gwscli` is single-account and dynamic-schema for interactive agent use).

Use [draft](../draft/SKILL.md) for big-doc wireframes and [write](../write/SKILL.md) for finished deliverables, and use connected apps only when native document context requires them.

## Workflow

### 1. Verify active profile

- Inspect `gws auth status` without printing secrets.
- Isolate profiles via `GOOGLE_WORKSPACE_CLI_CONFIG_DIR`, and remember `GOOGLE_WORKSPACE_CLI_TOKEN` and `GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE` override stored logins.
- Run `gws` from a `.env`-free temp directory because it auto-loads ancestor `.env` files, and confirm `user` before writing (`drive_upload.py` and `write`'s `draft_email.py` isolate `gws` automatically).

```bash
gws auth status
```

### 2. Check command help and schema

- Use `--help` for flags and unexpanded `gws schema` for request and response payloads per [CLI details and helpers](references/cli-details.md).

```bash
gws schema <service.resource.method>
gws schema <service.TypeName>
```

### 3. Start with bounded reads

- Constrain filters, date windows, and `fields` inside `--params`.
- Add `--page-all --page-limit <n>` (one JSON page per NDJSON line) only when needed, and retain `nextPageToken` and Drive `incompleteSearch` to detect truncation.

```bash
gws drive files list --params '{"pageSize":10,"q":"trashed = false","fields":"nextPageToken,incompleteSearch,files(id,name,mimeType)"}' --format json
```

### 4. Select the service path

- Follow [service recipes](references/services.md) or matching `gws <service> --help` `+helper` commands for Docs tabs, Sheets ranges, Gmail MIME, Calendar times, Slides, and Drive exports or uploads.

### 5. Serialize and dry-run writes

- Separate `--params` from `--json` per [file-based requests](references/requests.md), and inspect `--dry-run` (validates local serialization only).
- Follow [Chat formatting and threads](references/chat.md) for Google Chat messages.

### 6. Gate consequential writes

- Reuse authority for explicitly requested edits, keeping mutations minimal and idempotent via `requestId` or read-before-write.
- Ask before sending mail or Chat messages, destructive writes, permission changes, or one-off scope grants ([dot-cli authentication](../dot-cli/references/authentication.md)).

### 7. Verify by reading back

- Fetch the mutated resource and compare fields directly, since API acceptance never proves external delivery.

## References

- [services.md](references/services.md): Drive, Docs, Sheets, Gmail, Calendar, and Slides recipes.
- [requests.md](references/requests.md): File-based request serialization, dry-run checks, and failure decisions.
- [chat.md](references/chat.md): Google Chat markup modes, thread replies, and verification.
- [cli-details.md](references/cli-details.md): Local Workspace helpers and `gws` CLI diagnostics.

## Official Skills

- Audit upstream [googleworkspace/cli skills](https://github.com/googleworkspace/cli/tree/main/skills) before installing under [vendor-skill policy](../agent-harnesses/references/vendor-skills.md).

## Documentation

- [Google Workspace CLI](https://github.com/googleworkspace/cli)
- [Workspace API reference](https://developers.google.com/workspace)
- [Workspace CLI releases](https://github.com/googleworkspace/cli/releases)
- [Changelog](https://github.com/googleworkspace/cli/blob/main/CHANGELOG.md)
- Companion skills: [write](../write/SKILL.md) (Docs, Typst/Google Slides, Sheets, Gmail drafts), [draft](../draft/SKILL.md), [acli](../cloud-ops/references/acli.md), [gcloud](../gcloud/SKILL.md), [mcp-setup](../agent-harnesses/references/mcp-setup.md).
