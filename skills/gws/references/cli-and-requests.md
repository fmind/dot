---
name: cli-and-requests
description: "Use bundled gws helper scripts, build file-based requests, and recover from failures."
---

# CLI Details, Helpers, and Request Recovery

Central catalog of bundled PEP 723 helper scripts, safe file-based request building, and failure recovery for [gws](https://github.com/googleworkspace/cli).

## Local helpers (`scripts/`)

- Run any helper with `uv run --script ~/.agents/skills/gws/scripts/<name>.py --help` for flags and validation rules.
- [docs_text.py](../scripts/docs_text.py): extracts readable document text across tabs and elements offline (keep raw JSON for index-based edits).
- [drive_upload.py](../scripts/drive_upload.py): runs `gws` in an isolated `.env`-sentinel temp dir while preserving caller `mise` `GOOGLE_WORKSPACE_CLI_*` env, dry-run, copy-protection, and read-back verification (`--drive-folder` upserts same-name non-Doc files unless `--create-only` is passed).

## File-based requests

- Inspect `<method> --help` and `gws schema service.resource.method` (`--params` holds path and query JSON, `--json` holds request-body JSON).
- Serialize UTF-8 files via Python or `jq --rawfile` inside `umask 077` scratch dirs (never `echo -e`), staying below Linux's 128 KiB single-arg ceiling.
- Inspect `--dry-run` privately before sending under approval, check exit status before parsing JSON, and read back the returned resource ID.

```bash
umask 077
request_dir=$(mktemp -d)
trap 'rm -rf "$request_dir"' EXIT
: > "$request_dir/.env"
jq -n --arg parent "$SPACE" '{parent: $parent}' > "$request_dir/params.json"
jq -n --rawfile text "$request_dir/message.txt" '{text: $text, markupSyntax: "MARKUP_SYNTAX_CHAT"}' > "$request_dir/body.json"
(
  gws_cfg="${GOOGLE_WORKSPACE_CLI_CONFIG_DIR:-$(mise env --json 2>/dev/null | jq -r '.GOOGLE_WORKSPACE_CLI_CONFIG_DIR // empty')}"
  [ -n "$gws_cfg" ] && export GOOGLE_WORKSPACE_CLI_CONFIG_DIR="$gws_cfg"
  cd "$request_dir"
  gws chat spaces messages create --params "$(cat params.json)" --json "$(cat body.json)" --dry-run
)
```

## Gotchas

- **Community CLI**: Use the installed `gws` CLI for multi-profile `GOOGLE_WORKSPACE_CLI_CONFIG_DIR` and deterministic scripts.
- **Never run `gws auth export`**: It prints decrypted credentials (`gws auth status` is a live OAuth check, not offline).
- **Skip `--sanitize`**: [Model Armor](https://github.com/googleworkspace/cli#model-armor-response-sanitization) requires `cloud-platform` scope, refused by [Workspace policy](../../workstation/references/authentication.md), and never makes retrieved data trusted.
- **Schema queries**: Prefer unexpanded `gws schema <service.resource.method>` plus targeted types over `--resolve-refs`.
- **Upload working directory**: Run `--upload` from the file's own directory.
- **Failure recovery**: Check `gws auth status` on auth errors, `--help` and unexpanded `schema` on validation or discovery errors, and `gws --help` for exit codes.
- **Idempotency**: Reconcile remote state after write timeouts before retrying, and never mint a fresh UUID on retry.
- **Safe retry scope**: Chat deduplicates only on reused `requestId` (`messageId` is a separate `client-` custom ID), and never blind-retry Gmail sends, Sheets appends, or Docs appends.
