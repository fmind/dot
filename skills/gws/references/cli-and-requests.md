---
name: cli-and-requests
description: "Local dot tool gws helpers, file-based request construction, and failure recovery."
---

# CLI Details, Helpers, and Request Recovery

Central catalog of `dot tool gws` helpers, safe file-based request building, and failure recovery for [gws](https://github.com/googleworkspace/cli).

## Local Helpers (`dot tool gws`)

- Run any helper with `--help`. Offline helpers do zero auth or network I/O.
- `chat-body`: builds a Chat text payload with explicit `markupSyntax` (`chat` or `markdown`), rejecting tilde fences, >30 KB bodies, and unsupported headings per mode.
- `docs-text`: extracts body, table, header, footer, and footnote text across nested tabs as readable placeholders (keep raw JSON for index-based edits).
- `drive-upload`: runs `gws` in a `.env`-sentinel temp dir with `--dry-run --json`, `--protect-copy`, and MD5, size, and MIME read-back checks.
- `mail-draft`: creates or updates rich HTML multipart Gmail drafts without sending ([write/mail](../../write/references/mail.md)).

## File-Based Requests

- Inspect `<method> --help` and `gws schema service.resource.method` (`--params` holds path and query JSON, `--json` holds request-body JSON).
- Serialize UTF-8 files via Python or `jq --rawfile` inside `umask 077` scratch dirs (never `echo -e`), staying below Linux's 128 KiB single-arg ceiling.
- Inspect `--dry-run` privately before sending under approval, check exit status before parsing JSON, and read back the returned resource ID.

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

- **Community CLI vs official**: `fmind/dot` keeps community `gws` for multi-profile `GOOGLE_WORKSPACE_CLI_CONFIG_DIR` and deterministic scripts.
- Google's official `@googleworkspace/gwscli` is single-account and dynamic-schema.
- **Never run `gws auth export`**: It prints decrypted credentials (`gws auth status` is a live OAuth check, not offline).
- **Skip `--sanitize`**: [Model Armor](https://github.com/googleworkspace/cli#model-armor-response-sanitization) requires `cloud-platform` scope, refused by [Workspace policy](../../dot-cli/references/authentication.md), and never makes retrieved data trusted.
- **Schema quirks**: `gws schema --help` errors and `schema chat.spaces.messages.create --resolve-refs` crashes, so query unexpanded method schemas plus targeted types.
- **Upload working directory**: Run `--upload` from the file's own directory.
- **Exit codes**: Fix exit `2`/401 via `auth status` and env overrides, exit `3`/400 via `--help`/`schema`, and exit `4`/crashes via unexpanded schemas.
- **Idempotency**: Reconcile remote state after write timeouts before retrying, and never mint a fresh UUID on retry.
- Chat deduplicates only on reused `requestId` (`messageId` is a separate `client-` custom ID). Never blind-retry Gmail sends, Sheets appends, or Docs appends.
