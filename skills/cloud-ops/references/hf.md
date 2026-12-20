---
name: hf
description: "Operate Hugging Face models, datasets, Spaces, jobs: hf."
---

# Hugging Face CLI

Operate Hugging Face Hub with `hf` (`pypi:huggingface_hub`): auth, bounded transfers, cache hygiene, and authority gates on uploads and paid compute. Non-workstation hosts should set `HF_HUB_DISABLE_TELEMETRY=1` and `HF_HUB_DISABLE_UPDATE_CHECK=1`.

## Workflow

### 1. Verify account and inspect before downloading

- Check active identity via `hf auth whoami` (authenticate via `hf auth login` or env `HF_TOKEN`, never `hf auth token`).
- Inspect metadata via `hf models|datasets|spaces info|card <repo-id>` or `ls --limit 10` (`--limit` applies to `ls` only), or query remote Parquet in place via `hf datasets sql`.

### 2. Download into gitignored paths

- Check `dot doctor --headroom`, filter with `--include`/`--exclude`, preview sizes with `--dry-run`, and remember gated repos require prior web license acceptance.

```bash
hf download <repo-id> --local-dir models/<name>
hf download <owner>/<dataset> --repo-type dataset --local-dir data/<name>
```

### 3. Clean only task-owned cache

- Inspect `hf cache ls` (`HF_HOME` relocates future caches) and dry-run before passing `--yes`, requiring explicit approval for broad pruning.

```bash
hf cache ls
hf cache prune --dry-run
hf cache rm <repo-or-rev> --dry-run
```

### 4. Upload privately and gate paid compute

- Confirm repo, visibility, and license first, always passing `--private` on `repos create`, `upload`, and `buckets create` (missing targets inherit org or account public defaults). Preview `hf sync --dry-run` (`--delete` needs explicit approval) and verify via `hf models info` or `hf repos ls`.
- Preview `hf jobs [uv] run --dry-run` before billing, pass secrets by name (`--secrets HF_TOKEN`, never `NAME=value`; `--pool` rejects `--secrets`), isolate untrusted sandboxes (`--network none` or allowlist, avoiding `--forward-hf-token`), require approval before public exposure (`--expose-public`, `hf jobs expose <job_id> --public <port>`, `hf endpoints deploy --type public`), apply the same spend gate to `hf sandbox` and hourly `hf endpoints deploy`, and tear down with `hf jobs cancel`, `hf sandbox kill`, or `hf endpoints pause`.

## Gotchas

- **Use `hf`, never legacy `huggingface-cli`**: Pin `--revision <sha>` (auditing any `trust_remote_code`) and verify local bytes via `hf cache verify <repo-id> --revision <sha>` (`--local-dir`, `--fail-on-missing-files`).
- **Always pass `--dest` to `hf skills add`**: Omitting `--dest` symlinks into `.claude/skills` (`2.3.0+` skips only when `.claude/skills` already resolves to `.agents/skills`).

## Official Skills

- Upstream: `huggingface/skills` (audit immutable snapshots per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md) instead of unpinned `hf skills add <name>`). Install version-matched `hf-cli` only via `hf skills preview` and `hf skills add --dest .agents/skills` (or `hf skills update hf-cli --dest .agents/skills`).

## Documentation

- [hf CLI guide](https://huggingface.co/docs/huggingface_hub/en/guides/cli)
- [huggingface_hub releases](https://github.com/huggingface/huggingface_hub/releases)
- [huggingface/skills](https://github.com/huggingface/skills)
- Companion skills: [orchestration-and-competitions](../../mlops/references/orchestration-and-competitions.md), [python/foundation](../../python/references/foundation/GUIDE.md).
