---
name: headless-review
description: "Structured headless agy review with JSON schema and fail-closed exit checks."
---

# Structured Headless Reviews

Run structured `agy` reviews from the target repository via `dot review` against [review.schema.json](references/review.schema.json), which mirrors `_reviewer_base.md`'s Output Contract (`verdict`, `summary`, `P0`-`P2` `findings`, `deletions`, `unverified`).

Host tool allowlists and permission boundaries live in [cross-harness-agents](../cross-harness-agents.md#permission-limits).

## Workflow

### 1. Run preflight checks and capture frozen evidence

- `dot review` runs the in-process context budget check and walks `$PWD` to the git root.
- It refuses any local `.agents/{agents,agents.json,hooks.json,mcp_config.json,plugins*}` or sibling harness config.
- It captures `git diff --no-ext-diff --no-textconv HEAD` (falling back to `--cached`), `git status --short`, and a bounded `manifest.txt` (`git ls-files`, capped at `2000` entries), writes `0600` evidence files, declares present root docs (`AGENTS.md`, `DESIGN.md`, `SECURITY.md`, or `none`), passes `--no-server`, and emits validated `structured_output` JSON.

```bash
dot review --mode code --agent fmind-review-code --model <model> --effort medium --timeout 20m
```

### 2. Isolate `fmind-review-factcheck` on secret-bearing repos

- `--mode factcheck --extract <sanitized-file>` rejects symlinks and copies only the extract into a `0700` `/var/tmp` sandbox.
- It merges `~/.gemini/antigravity-cli/settings.json` `.permissions.deny` with loopback and cloud-metadata `read_url` or `execute_url` denies, then enforces the same fail-closed verdict check.

```bash
dot review --mode factcheck --extract /path/to/sanitized-extract.md --model <model> --effort medium --timeout 15m
```

## Gotchas

### Flags and timeouts

- **Model and effort flags**: Top-level `agy --agent` ignores frontmatter `model:`, so pass `--model <model> --effort medium` or an effort-suffixed ID (never both). Use `--model <fast-model> --effort medium` for fast Round 2 and routine diff checks, reserving step-up models or `high`/`xhigh` for release gates.
- **Bound timeouts**: Always pass `--print-timeout` on raw `agy` calls because the `0s` default waits unboundedly and large repo reviews take ~15m.
- **Outputs and streaming**: Keep output files distinct, retain stderr, and track `usage` separately per [headless docs](https://antigravity.google/docs/cli/headless/).
- **Multi-turn pipes**: Pair `--input-format stream-json --output-format stream-json` without `-p` (`--json-schema` persists across resumed `--conversation` turns).

### Schema and exit checks

- **Fail-closed verdict check**: Require exit `0`, `status == "SUCCESS"`, absent `finished_reason`, empty `denied_actions`, and object `structured_output`.
- **Prefer `--json-schema` over plain JSON**: Plain JSON can duplicate `response` text around `{}` on `finish`, and `denied_actions` may stay `null` when `permissions.deny` blocks a read.
- **Exit codes**: `dot review` exits `0` on valid verdict, `1` on preflight or verdict failure, and `2` on usage errors (raw `agy` exits `3` on `--print-timeout` or model errors).
