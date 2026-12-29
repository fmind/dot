---
name: cli-and-requests
description: "Local dot tool gws helpers, file-based request construction, and failure recovery."
---

# CLI Details, Helpers, and Request Recovery

Local `dot tool gws` helpers, file-based request construction, and failure recovery for `gws`.

## Local Helpers

### Offline stdin/file to JSON helpers

- Run via `dot tool gws <action> --help` with no auth or network I/O.
- `dot tool gws chat-body`: builds a Chat text payload with explicit `markupSyntax` (`chat` or `markdown`), rejecting tilde fences, >30 KB bodies, and unsupported headings per mode.
- `dot tool gws docs-text`: extracts body, table, header, footer, and footnote text across nested tabs as readable placeholders (keep raw JSON for index-based edits).

### Authenticated Drive and Gmail helpers

- `dot tool gws drive-upload`: runs `gws` inside a private `.env`-sentinel temp dir for Drive uploads or upserts with `--dry-run --json`, `--protect-copy`, and MD5, size, and MIME read-back checks.
- `dot tool gws mail-draft`: creates or updates rich HTML multipart Gmail drafts without sending ([write/mail](../../write/references/mail.md)).

## File-Based Requests

### Build payloads safely without shell escaping

- Inspect `<method> --help` and `gws schema service.resource.method` (`--params` holds path and query JSON, and `--json` holds request-body JSON).
- Serialize UTF-8 files via Python or `jq --rawfile` inside `umask 077` scratch dirs (never `echo -e`), keeping payloads below Linux's 128 KiB single-arg ceiling.
- Verify dry-run output privately before dropping `--dry-run` under user authority, check exit status before parsing JSON, and read back the returned resource ID.

```bash
umask 077
request_dir=$(mktemp -d)
trap 'rm -rf "$request_dir"' EXIT
: > "$request_dir/.env"
jq -n --arg parent "$SPACE" '{parent: $parent}' > "$request_dir/params.json"
dot tool gws chat-body "$request_dir/message.txt" > "$request_dir/body.json"
(
  cd "$request_dir"
  gws chat spaces messages create --params "$(cat params.json)" --json "$(cat body.json)" --dry-run
)
```

## Gotchas

### Auth, schema, and upload quirks

- **Community CLI choice**: `fmind/dot` retains community `gws` for multi-profile `GOOGLE_WORKSPACE_CLI_CONFIG_DIR` and deterministic scripts.
- **Official CLI contrast**: Google's official `@googleworkspace/gwscli` is single-account and dynamic-schema.
- **Never run `gws auth export`**: It prints decrypted credentials (`gws auth status` is a live OAuth check, not offline).
- **Skip `--sanitize`**: [Model Armor](https://github.com/googleworkspace/cli#model-armor-response-sanitization) requires `cloud-platform` scope, refused by [Workspace policy](../../dot-cli/references/authentication.md), and never makes retrieved data trusted.
- **Schema quirks**: `gws schema --help` errors and `schema chat.spaces.messages.create --resolve-refs` crashes, so query unexpanded method schemas plus targeted types.
- **Upload working directory**: Run `--upload` from the file's own directory.

## Failure Decisions

| Failure                      | Next action                                                                  |
| ---------------------------- | ---------------------------------------------------------------------------- |
| Exit 2, 401, wrong identity  | Check `auth status` and env overrides, then repair the target profile once   |
| 403                          | Check reason, scope, API enablement, and ACLs (changes need approval)        |
| Exit 3 or 400                | Recheck `--help`/`schema`, types, resource names, `q` escaping, and `fields` |
| Exit 4 or schema crash       | Retry bounded discovery or inspect unexpanded `schema` plus referenced type  |
| 429 or transient 5xx on read | Honor `Retry-After` with bounded backoff                                     |
| Timeout/error on write       | Reconcile remote state before retrying with the original idempotency key     |

- Chat deduplicates retries only when reusing the saved `requestId` query parameter (`messageId` is a separate `client-` custom ID).
- Never blind-retry Gmail sends, Sheets appends, or Docs appends, and never mint a fresh UUID on retry.

## Documentation

- [googleworkspace/cli](https://github.com/googleworkspace/cli)
- [Chat create](https://developers.google.com/workspace/chat/api/reference/rest/v1/spaces.messages/create)
