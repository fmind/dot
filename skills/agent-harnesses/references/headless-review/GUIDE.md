---
name: headless-review
description: "Structured headless agy review with JSON schema and fail-closed exit checks."
---

# Structured Headless Reviews

Run structured `agy` reviews from the target repository against [review.schema.json](references/review.schema.json), which mirrors `_reviewer_base.md`'s Output Contract (`verdict`, `summary`, `P0`-`P2` `findings`, `deletions`, `unverified`).

Host tool allowlists and permission boundaries live in [cross-harness-agents](../cross-harness-agents.md#permission-limits).

## Workflow

### 1. Run preflight shadowing check and capture frozen evidence

- Run `dot context --check` at the repo root and walk `$PWD` up to the git root, refusing any project agent or config path or symlink below because project profiles silently shadow global roles.
- Run deterministic gates first and write diffs, a bounded manifest (`git ls-files` or `find`), `--help`, gate logs, and PNG/DOM renders into a read-only `--add-dir` temp dir so `read_file`-only reviewers do not guess files.
- Always pass absolute paths in `-p`, since clean-context `agy` reviewers strip CWD and fail closed (`BLOCK`) on unreadable primary targets.

```bash
set -eu
repo_root="$(cd "$(git rev-parse --show-toplevel 2>/dev/null || pwd -P)" && pwd -P)"
dot context --check --project "$repo_root"
walk_dir="$(pwd -P)"
while :; do
  for suspect in \
    "$walk_dir/.agents/agents" "$walk_dir/.agents/agents.json" \
    "$walk_dir/.agent/agents" "$walk_dir/_agents/agents" "$walk_dir/_agent/agents" \
    "$walk_dir/.gemini/config.json" "$walk_dir/.github/agents" "$walk_dir/.pi/agents"; do
    if [ -e "$suspect" ] || [ -L "$suspect" ]; then
      printf 'refusing untrusted repo agent path: %s\n' "$suspect" >&2
      exit 1
    fi
  done
  [ "$walk_dir" = "$repo_root" ] || [ "$walk_dir" = "/" ] && break
  walk_dir="$(dirname "$walk_dir")"
done
render_dir="$(cd "$(mktemp -d /tmp/agy-review.XXXXXX)" && pwd -P)"
trap 'rm -rf -- "$render_dir"' EXIT INT TERM
agy_review="$render_dir/review.json"
git diff > "$render_dir/working.diff"
git status --short > "$render_dir/files.txt"
agy --agent fmind-review-code --model gemini-helium-medium --print-timeout 20m --output-format json \
  --sandbox --disable-slash-commands --settings '{"allowNonWorkspaceAccess":false}' --add-dir "$render_dir" \
  --json-schema ~/.agents/skills/agent-harnesses/references/headless-review/references/review.schema.json \
  -p "Read $render_dir/working.diff, $render_dir/files.txt, and referenced files under $PWD using absolute paths against your Audit Rubric." \
  > "$agy_review"
jq -e '.status == "SUCCESS" and (.finished_reason // null) == null and (.structured_output.verdict | IN("PASS", "REVISE", "BLOCK"))' "$agy_review" >/dev/null
```

### 2. Isolate `fmind-review-factcheck` on secret-bearing repos

- Copy only sanitized extracts into a canonical `/var/tmp` sandbox and validate the JSON verdict on separate statements under `set -eu`.
- Merge `~/.gemini/antigravity-cli/settings.json` `.permissions.deny` with loopback and cloud-metadata `read_url`/`execute_url` denies via `jq` so `--settings` array replacement preserves local denies.

```bash
set -eu
fact_dir="$(cd "$(mktemp -d /var/tmp/agy-factcheck.XXXXXX)" && pwd -P)"
trap 'rm -rf -- "$fact_dir"' EXIT INT TERM
if [ -f ~/.gemini/antigravity-cli/settings.json ]; then
  base_deny="$(jq -c '.permissions.deny // []' ~/.gemini/antigravity-cli/settings.json)"
else
  base_deny='[]'
fi
fact_settings="$(jq -cn --argjson base "$base_deny" \
  '{allowNonWorkspaceAccess:false, permissions:{deny:($base + [
    "read_url(localhost)","execute_url(localhost)","read_url(127.0.0.1)","execute_url(127.0.0.1)",
    "read_url([::1])","execute_url([::1])","read_url(0.0.0.0)","execute_url(0.0.0.0)",
    "read_url(169.254.169.254)","execute_url(169.254.169.254)",
    "read_url(metadata.google.internal)","execute_url(metadata.google.internal)"
  ] | unique)}}')"
# copy sanitized draft extracts into "$fact_dir/extract.md", then run:
(cd "$fact_dir" && agy --agent fmind-review-factcheck --model gemini-helium-medium --print-timeout 15m --output-format json \
  --sandbox --disable-slash-commands --settings "$fact_settings" \
  --json-schema ~/.agents/skills/agent-harnesses/references/headless-review/references/review.schema.json \
  -p "Fact-check $fact_dir/extract.md strictly against your Audit Rubric.") > "$fact_dir/review.json"
jq -e '.status == "SUCCESS" and (.finished_reason // null) == null and (.structured_output.verdict | IN("PASS", "REVISE", "BLOCK"))' "$fact_dir/review.json" >/dev/null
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
