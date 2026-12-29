---
name: saas-ops
description: "Operate Atlassian (acli), Hugging Face (hf), and Datadog (pup) CLIs safely with bounded reads and secret guards."
---

# SaaS & Observability CLIs

Follow shared install, scoping, and mutation rules in [cloud-ops](../SKILL.md).

## Atlassian

Atlassian ships no `acli` skill and is transitioning toward Teamwork Graph CLI (`twg`), so treat `acli` as legacy-watch.

- **Auth on stdin**: Authenticate via `acli auth` (OAuth) or `acli jira auth` and `acli confluence auth`, piping tokens on stdin and never in argv.
- **Bounded reads**: Pass JQL limits, `--fields`, and `--json`, scan outbound text with Betterleaks, and read back writes with `comment` in `--fields`.
- **Bulk mutation trap**: `--jql` and `--filter` on `transition`, `edit`, or `comment` hit every match, and `--yes` never grants authority.
- **Confluence is read-only**: `acli` cannot edit Confluence pages, so use Rovo MCP (`atlassian/atlassian-mcp-server`, `--list` before writes) per [mcp-setup](../../agent-harnesses/references/mcp-setup.md).
- **Copy and markup**: Shape text per [humanize](../../humanize/SKILL.md) and [ADF panels](../../humanize/references/primitives.md#channel-primitives), passing content via `--description-file` and `--body-file`.

## Hugging Face

Pin `pypi:huggingface_hub` per project. `fmind/dot` exports `HF_HUB_DISABLE_TELEMETRY=1` and `HF_HUB_DISABLE_UPDATE_CHECK=1`, so set them on unconfigured hosts.

- **Command and identity**: Use `hf` (not `huggingface-cli`), verify `hf auth whoami` (never `hf auth token`), pin `--revision <sha>`, and audit `trust_remote_code`.
- **Disk headroom**: Check space via `dot doctor --headroom` before large downloads.
- **Private default trap**: Always pass `--private` because `repos create`, `upload`, and `buckets create` inherit public org defaults when omitted.
- **Gate compute and deletes**: Preview `hf cache prune`, `hf sync`, and `hf jobs run` with `--dry-run`, and get approval for public endpoints or `--delete`.
- **Job secrets**: Pass secrets by name via `--secrets HF_TOKEN` and avoid `--forward-hf-token`.
- **Vendor skills**: Audit immutable `huggingface/skills` snapshots instead of unpinned `hf skills add`.
- Pass `--dest .agents/skills` when installing `hf-cli`, or it symlinks into `.claude/skills`.

## Datadog

Pin `github:DataDog/pup` per project. Tokens live in `~/.config/pup/` (`0600`).

- **Auth**: Prefer OAuth2 PKCE (`pup auth login --read-only --site <site> --org <name>`) over long-lived API or app keys unless CI needs service accounts.
- **Site flag quirk**: Pass `--read-only`, `DD_SITE=<site>` (`--site` works only on `pup auth`), `--org <name>`, `--from`, `--to`, and `--limit`.
- Keep the full response envelope when checking pagination.
- **Trust and secret bans**: Pass `--trust-site` only after verifying non-Datadog gateways.
- Never read `~/.config/pup/` or run `pup auth token`, `pup api-keys`, or `pup app-keys`.
- **Mutations and vendor skills**: Require approval before `-y`, writes, `pup bits`, or `pup acp`, and never run `pup skills install` or `pup setup` unapproved.
