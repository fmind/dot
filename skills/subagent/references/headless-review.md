---
name: headless-review
description: "Run structured headless reviews across agy, pi, and copilot with JSON schema and fail-closed exit checks."
---

# Structured Headless Reviews

Run structured headless reviews directly with `agy`, `pi`, or `copilot` using compiled `fmind-review-*` roles and [review.schema.json](review.schema.json).

Host tool allowlists and permission boundaries live in [authoring](authoring.md#host-permission-limits).

## Workflow

### 1. Capture frozen evidence and vet repo overrides

- Inspect repo `.agents/`, `.gemini/`, `.pi/`, and `.github/` customizations before launching headless runs on untrusted repos.
- Capture a frozen diff (`git diff origin/main...HEAD` or `--cached`), `git status --short`, and relevant root docs into a `0700` temp file (`0600`) before invoking any shell-less reviewer (even for a single role).
- Use `agy` (default) without `--sandbox` for maximum autonomy alongside `--json-schema`, passing `--model` and `--effort` explicitly.

```bash
diff_dir="$(mktemp -d /var/tmp/review-XXXXXX)" && chmod 700 "$diff_dir"
git diff origin/main...HEAD > "$diff_dir/diff.patch"
agy --no-server --agent fmind-review-code --model <model> --effort medium --print-timeout 15m \
  --output-format json --disable-slash-commands \
  --json-schema ~/.agents/skills/subagent/references/review.schema.json \
  -p "Audit $diff_dir/diff.patch read-only against your Audit Rubric and Output Contract."
```

### 2. Isolate `fmind-review-factcheck` on secret-bearing repos

- Copy only the sanitized non-secret extract (never symlinks) into an isolated `0700` `/var/tmp` directory and run `agy` from inside that directory with `allowNonWorkspaceAccess: false` so web search never sees repo files.
- Keep `pi` and `copilot` reviewers air-gapped with no web search tool.

```bash
sandbox="$(mktemp -d /var/tmp/factcheck-XXXXXX)" && chmod 700 "$sandbox"
install -m 0600 /path/to/sanitized-extract.md "$sandbox/extract.md"
(
  cd "$sandbox"
  agy --no-server --agent fmind-review-factcheck --model <model> --effort medium --print-timeout 15m \
    --output-format json --disable-slash-commands \
    --settings '{"allowNonWorkspaceAccess":false}' \
    --json-schema ~/.agents/skills/subagent/references/review.schema.json \
    -p "Audit $sandbox/extract.md read-only against your Audit Rubric and Output Contract."
)
```

## Harness deltas & gotchas

### Multi-harness execution and isolation

- **`agy` (default)**: Runs unsandboxed with `--no-server`, `--disable-slash-commands`, and `--json-schema` (read-only bounds come from the compiled reviewer's tool allowlist and `commandExecutionPolicy: "off"`).
- **`pi`**: Has no `--agent` flag, so pass `-p --mode json --no-session --no-approve --no-extensions --no-mcp --no-skills --no-context-files --tools read,grep,find,ls --system-prompt ~/.pi/agent/agents/<role>.md "<prompt>"` (maps `--effort none` to `--thinking off`).
- **`copilot`**: Pass `-p "<prompt>" -s --agent <role> --no-custom-instructions --disable-builtin-mcps --allow-tool read --deny-tool write --deny-tool shell --deny-tool memory --deny-tool url` (explicit `--deny-tool` overrides workstation `allow-all` defaults).

### Flags, timeouts, and exit checks

- **Model and effort override**: Top-level `agy --agent` ignores frontmatter `model:`, so pass `--model <model> --effort medium` or an effort-suffixed ID (never both).
- **Tiered effort defaults**: Use a fast model with `medium` effort for Round 2 and routine diffs, reserving step-up models or `high`/`xhigh` for release gates.
- **Bound timeouts**: Always pass `--print-timeout` on `agy` calls because the `0s` default waits unboundedly and large repo reviews take ~15m.
- **Fail-closed `agy` JSON check**: On `agy --output-format json --json-schema`, require exit `0`, `status == "SUCCESS"`, absent `finished_reason`, empty `denied_actions`, and valid object `structured_output` matching [review.schema.json](review.schema.json).
- **JSONL hosts**: Note that `copilot` and `pi` emit JSONL without a `structured_output` wrapper.
- **Prefer `--json-schema` on `agy`**: Plain JSON can duplicate `response` text around `{}` on `finish`, and `denied_actions` may stay `null` on deny hits.
- **Raw `agy` exit `3`**: Indicates timeout or model error.
