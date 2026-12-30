---
name: headless-review
description: "Structured headless reviews across agy, pi, and copilot with JSON schema and fail-closed exit checks."
---

# Structured Headless Reviews

Run structured headless reviews directly with `agy`, `pi`, or `copilot` using compiled `fmind-review-*` roles and [review.schema.json](review.schema.json).

Host tool allowlists and permission boundaries live in [authoring](authoring.md#host-permission-limits).

## Workflow

### 1. Capture frozen evidence and vet repo overrides

- Inspect repo `.agents/`, `.gemini/`, `.pi/`, and `.github/` customizations before launching headless runs on untrusted repos.
- Capture a frozen diff (`git diff origin/main...HEAD` or `--cached`), `git status --short`, and relevant root docs in a `0700` temp file (`0600`) when reviewing across multiple roles.
- Use `agy` (default) for sandboxed runs with `--json-schema`, passing `--model` and `--effort` explicitly.

```bash
agy --no-server --agent fmind-review-code --model <model> --effort medium --print-timeout 15m \
  --output-format json --sandbox --disable-slash-commands \
  --json-schema ~/.agents/skills/subagent/references/review.schema.json \
  -p "Audit git diff origin/main...HEAD read-only against your Audit Rubric and Output Contract."
```

### 2. Isolate `fmind-review-factcheck` on secret-bearing repos

- Copy only the sanitized non-secret extract (never symlinks) into an isolated `0700` `/var/tmp` directory and run `agy` with `allowNonWorkspaceAccess: false` so web search never sees repo files.
- Keep `pi` and `copilot` reviewers air-gapped with no web search tool.

```bash
sandbox="$(mktemp -d /var/tmp/factcheck-XXXXXX)"
cp /path/to/sanitized-extract.md "$sandbox/extract.md"
agy --no-server --agent fmind-review-factcheck --model <model> --effort medium --print-timeout 15m \
  --output-format json --sandbox --disable-slash-commands \
  --settings '{"allowNonWorkspaceAccess":false}' \
  --json-schema ~/.agents/skills/subagent/references/review.schema.json \
  -p "Audit $sandbox/extract.md read-only against your Audit Rubric and Output Contract."
```

## Harness Deltas & Gotchas

### Multi-harness execution and isolation

- **`agy` (default)**: Runs sandboxed with `--no-server`, `--disable-slash-commands`, and `--json-schema`.
- **`pi`**: Pass `--no-session --no-approve --no-extensions --no-mcp --no-skills --no-context-files --tools read,grep,find,ls` with compiled `~/.pi/agent/agents/<role>.md` (note `pi` has no OS sandbox or path-deny filter, and maps `--effort none` to `--thinking off`).
- **`copilot`**: Pass `--agent <role> --no-custom-instructions --disable-builtin-mcps --allow-tool read`, blocking `write`, `shell`, `memory`, and `url`.

### Flags, timeouts, and exit checks

- **Model and effort override**: Top-level `agy --agent` ignores frontmatter `model:`, so pass `--model <model> --effort medium` or an effort-suffixed ID (never both).
- Use a fast model with `medium` effort for Round 2 and routine diffs, reserving step-up models or `high`/`xhigh` for release gates.
- **Bound timeouts**: Always pass `--print-timeout` on `agy` calls because the `0s` default waits unboundedly and large repo reviews take ~15m.
- **Fail-closed verdict check**: Require exit `0`, `status == "SUCCESS"`, absent `finished_reason`, empty `denied_actions`, and valid object `structured_output` matching [review.schema.json](review.schema.json).
- **Prefer `--json-schema` on `agy`**: Plain JSON can duplicate `response` text around `{}` on `finish`, and `denied_actions` may stay `null` on deny hits.
- **Raw `agy` exit `3`**: Indicates timeout or model error.
