---
name: headless-review
description: "Structured headless agy review with JSON schema and fail-closed exit checks."
---

# Structured Headless Reviews

Run structured `agy` reviews from the target repository via `dot review` using the embedded schema (`dot review --print-schema`).

It mirrors `_reviewer_base.md`'s Output Contract (`verdict`, `summary`, `P0`-`P2` `findings`, `deletions`, `unverified`).

Host tool allowlists and permission boundaries live in [cross-harness-agents](cross-harness-agents.md#permission-limits).

## Workflow

### 1. Run preflight checks and capture frozen evidence

- `dot review` uses `dot.yaml` `review.*` defaults (`gemini-helium`, `medium`, `20m`). Short role aliases: `code`, `design`, `security`, `factcheck`, `human`, `project`, `uiux`, `visuals`.
- It supports repeatable `--agent` for parallel fan-out on one frozen diff and accepts `--base <ref>` in code mode.
- It refuses any local `.agents/{agents,agents.json,hooks.json,mcp_config.json,plugins*}` or sibling harness config.
- Pass `--allow-repo-mcp` to opt in to a valid root `.agents/mcp_config.json` with built-in `fmind-review-*` agents (`inheritMcp: false`).
- It captures `git diff --no-ext-diff --no-textconv HEAD` (or `--base <ref>`, falling back to `--cached`) and `git status --short` (or `--name-status` with `--base`).
- It also writes a bounded `manifest.txt` (`git ls-files`, capped at `2000` entries).
- It writes `0600` evidence files, declares present root docs (`AGENTS.md`, `DESIGN.md`, `SECURITY.md`, or `none`), and passes `--no-server`.
- It prints a human-readable summary by default, and `-j`/`--json` emits validated JSON (single verdict or `{"verdict","agents":[...]}` on multi-agent runs).
- Pass `-q`/`--quiet` to trim output, `--fail-on block|revise` to exit `1` when met, and `-n`/`--dry-run` to run preflight without invoking `agy`.

```bash
dot review --base origin/main --agent code --agent security --timeout 20m --fail-on block --json
```

### 2. Isolate `fmind-review-factcheck` on secret-bearing repos

- `--mode factcheck --extract <sanitized-file>` rejects symlinks and copies only the extract into a `0700` `/var/tmp` sandbox.
- It merges `~/.gemini/antigravity-cli/settings.json` `.permissions.deny` with loopback and cloud-metadata `read_url` or `execute_url` denies, then enforces the same fail-closed verdict check.

```bash
dot review --mode factcheck --extract /path/to/sanitized-extract.md --model <model> --effort medium --timeout 15m
```

## Gotchas

### Flags and timeouts

- **Model and effort flags**: Top-level `agy --agent` ignores frontmatter `model:`, so pass `--model <model> --effort medium` or an effort-suffixed ID (never both).
- Use `--model <fast-model> --effort medium` for fast Round 2 and routine diff checks, reserving step-up models or `high`/`xhigh` for release gates.
- **Bound timeouts**: Always pass `--print-timeout` on raw `agy` calls because the `0s` default waits unboundedly and large repo reviews take ~15m.
- **Outputs and streaming**: Keep output files distinct, retain stderr, and track `usage` separately per [headless docs](https://antigravity.google/docs/cli/headless/).
- **Multi-turn pipes**: Pair `--input-format stream-json --output-format stream-json` without `-p` (`--json-schema` persists across resumed `--conversation` turns).

### Schema and exit checks

- **Fail-closed verdict check**: Require exit `0`, `status == "SUCCESS"`, absent `finished_reason`, empty `denied_actions`, and object `structured_output`.
- **Prefer `--json-schema` over plain JSON**: Plain JSON can duplicate `response` text around `{}` on `finish`, and `denied_actions` may stay `null` when `permissions.deny` blocks a read.
- **Exit codes**: `dot review` exits `0` on valid verdict (below `--fail-on`), `1` on preflight/verdict failure or met `--fail-on`, and `2` on usage errors (raw `agy` exits `3` on `--print-timeout` or model errors).
