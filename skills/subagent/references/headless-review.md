---
name: headless-review
description: "Structured headless reviews across agy, pi, and copilot with JSON schema and fail-closed exit checks."
---

# Structured Headless Reviews

Run structured headless reviews via `dot review` (inspect flags via `dot review --help` and defaults via `dot config`).

The JSON schema (`dot review --print-schema`) mirrors `_reviewer_base.md` (`verdict`, `summary`, `P0`-`P2` `findings`, `deletions`, `unverified`).

Host tool allowlists and permission boundaries live in [authoring](authoring.md#host-permission-limits).

## Workflow

### 1. Run preflight checks and capture frozen evidence

- `dot review` refuses untrusted repo agent customizations (agents, hooks, MCP, plugins, rules, settings, workflows) across harness roots.
- Pass `--allow-repo-mcp` only to opt in to a valid root `.agents/mcp_config.json` with built-in `fmind-review-*` agents (`inheritMcp: false`).
- Captures a frozen diff (`HEAD`, `--base <ref>`, or `--cached`), bounded lockfile diff, status, tracked-file manifest, and root governance docs in `0600` files.
- Select the harness via `--harness agy|pi|copilot` (defaults to `review.harness` or `agy`).
- Pass repeatable `--agent` role aliases to fan out in parallel on one frozen diff, and `--fail-on block|revise` for CI or release gates.

```bash
dot review --base origin/main --agent code --agent security --timeout 20m --fail-on block --json
dot review --harness pi --base origin/main --agent code --json
dot review --harness copilot --base origin/main --agent code --effort medium --json
```

### 2. Isolate `fmind-review-factcheck` on secret-bearing repos

- `--mode factcheck --extract <sanitized-file>` requires `--harness agy` because `pi` and `copilot` reviewers stay air-gapped with no web search tool.
- It rejects symlinks and copies only the extract into a `0700` `/var/tmp` sandbox with the managed deny floor.

```bash
dot review --mode factcheck --extract /path/to/sanitized-extract.md --model <model> --effort medium --timeout 15m
```

## Harness Deltas & Gotchas

### Multi-harness execution and isolation

- **`agy` (default)**: Runs sandboxed with `--no-server`, `--disable-slash-commands`, and `--json-schema`, applying `review.model`/`review.effort` defaults.
- **`pi`**: Stages compiled `~/.pi/agent/agents/<agent>.md` with `--no-session --no-approve --no-extensions --no-mcp --no-skills --no-context-files`.
- Restricts `pi` to `--tools read,grep,find,ls` (no OS sandbox or path-deny filter), applies `dot.yaml` `review.model`/`review.effort` when `review.harness: pi`, and maps `--effort none` to `--thinking off`.
- **`copilot`**: Runs `--agent <agent>` with `--no-custom-instructions --disable-builtin-mcps --allow-tool read`, blocking `write`, `shell`, `memory`, and `url`.
- Expands the managed secret-path deny floor onto `--deny-tool read(...)` and applies `dot.yaml` `review.model`/`review.effort` when `review.harness: copilot`.

### Flags, timeouts, and exit checks

- **Model and effort override**: Top-level `agy --agent` ignores frontmatter `model:`, so pass `--model <model> --effort medium` or an effort-suffixed ID (never both).
- Use a fast model with `medium` effort for Round 2 and routine diffs, reserving step-up models or `high`/`xhigh` for release gates.
- **Bound timeouts**: Always pass `--print-timeout` on raw `agy` calls because the `0s` default waits unboundedly and large repo reviews take ~15m.
- **Fail-closed verdict check**: `agy` requires exit `0`, `status == "SUCCESS"`, absent `finished_reason`, empty `denied_actions`, and object `structured_output`.
- `pi` and `copilot` must emit one valid JSON object matching `review.schema.json` with no surrounding prose (optional single JSON fence unwrapped).
- **Prefer `--json-schema` on raw `agy`**: Plain JSON can duplicate `response` text around `{}` on `finish`, and `denied_actions` may stay `null` on deny hits.
- **Exit codes**: `dot review` exits `0` on valid verdict below `--fail-on`, `1` on preflight/verdict failure or met `--fail-on`, and `2` on usage errors.
- Raw `agy` exits `3` on timeout/model error.
