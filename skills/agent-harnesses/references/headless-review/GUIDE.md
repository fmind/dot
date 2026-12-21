---
name: headless-review
description: "Structured headless agy review with JSON schema and fail-closed exit checks."
---

# Structured Headless Reviews

Run structured `agy` reviews from the target repository against [review.schema.json](references/review.schema.json), which mirrors `_reviewer_base.md`'s Output Contract (`verdict`, `summary`, `P0`-`P2` `findings`, `deletions`, `unverified`).

Host tool allowlists and permission boundaries live in [cross-harness-agents](../cross-harness-agents.md#permission-limits).

## Workflow

### 1. Run preflight shadowing check and capture frozen evidence

- Run [run_review.py](scripts/run_review.py) from the target repo: it runs `dot context --check`, walks `$PWD` to the git root refusing any local `.agents/{agents,agents.json,hooks.json,mcp_config.json,plugins*}` or sibling harness config, captures `git diff HEAD` (falling back to `--cached`), mounts the temp evidence dir via `--add-dir`, passes `--no-server`, and prints the validated `.structured_output` JSON before cleaning up.

```bash
python3 -I ~/.agents/skills/agent-harnesses/references/headless-review/scripts/run_review.py \
  --mode code --agent fmind-review-code --model gemini-helium-medium --timeout 20m
```

### 2. Isolate `fmind-review-factcheck` on secret-bearing repos

- Pass `--mode factcheck --extract <sanitized-file>`: the script copies only the extract into a `0700` `/var/tmp` sandbox, merges `~/.gemini/antigravity-cli/settings.json` `.permissions.deny` with loopback and cloud-metadata `read_url`/`execute_url` denies, and enforces the same fail-closed verdict check.

```bash
python3 -I ~/.agents/skills/agent-harnesses/references/headless-review/scripts/run_review.py \
  --mode factcheck --extract /path/to/sanitized-extract.md --model gemini-helium-medium --timeout 15m
```

## Gotchas

### Flags and timeouts

- **Model and effort flags**: Top-level `agy --agent` ignores frontmatter `model:`, so pass `--model gemini-helium --effort medium` or `--model gemini-helium-medium` (never both).
- **Bound timeouts**: Always pass `--print-timeout` because the `0s` default waits unboundedly and large repo reviews take ~15m.
- **Outputs and streaming**: Keep output files distinct, retain stderr, track `usage` separately ([headless docs](https://antigravity.google/docs/cli/headless/), `agy changelog`), and pair `--input-format stream-json --output-format stream-json` without `-p` for multi-turn pipes (`--json-schema` persists across resumed `--conversation` turns).

### Schema and exit checks

- **Fail-closed verdict check**: Require exit `0`, `status == "SUCCESS"`, absent `finished_reason` (`print_timeout`/`interrupted`/`error`), and object `structured_output`.
- **Prefer `--json-schema` over plain JSON**: Plain JSON can duplicate `response` text around `{}` on `finish`, and `denied_actions` stays `null` even when `permissions.deny` blocks a read (rely on `_reviewer_base.md`'s fail-closed `BLOCK`).
- **Exit codes**: `--print-timeout` and model or agent errors exit `3`, while bad `--json-schema`, unknown `--model`, or unknown `--agent` exit `1`.
