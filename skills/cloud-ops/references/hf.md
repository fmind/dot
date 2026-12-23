---
name: hf
description: "Operate Hugging Face models, datasets, Spaces, jobs: hf."
---

# Hugging Face CLI

Operate Hugging Face Hub with `hf` (`pypi:huggingface_hub`) for auth, bounded transfers, cache hygiene, and gated uploads or paid compute.

`pypi:huggingface_hub` is not globally installed in `fmind/dot`, so pin it per project with `mise use --pin pypi:huggingface_hub` or add it to unmanaged `~/.config/mise/config.local.toml`.

`fmind/dot` still exports `HF_HUB_DISABLE_TELEMETRY=1` and `HF_HUB_DISABLE_UPDATE_CHECK=1` globally in `dot_config/mise/config.toml` for project-pinned installs, while non-workstation hosts should set them explicitly.

## Workflow

### 1. Verify account and inspect before downloading

- Check active identity with `hf auth whoami`, authenticating via `hf auth login` or `HF_TOKEN` (never `hf auth token`).
- Pass `--limit` on `ls` only, and query remote Parquet in place via `hf datasets sql`.

```bash
hf auth whoami
hf models info <repo-id>
hf models ls --limit 10
hf datasets sql "SELECT * FROM train LIMIT 5"
```

### 2. Download into gitignored paths

- Check `dot doctor --headroom`, filter with `--include` or `--exclude`, and preview sizes with `--dry-run`.
- Remember gated repos require prior web license acceptance.

```bash
hf download <repo-id> --local-dir models/<name>
hf download <owner>/<dataset> --repo-type dataset --local-dir data/<name>
```

### 3. Clean only task-owned cache

- Inspect `hf cache ls` (`HF_HOME` relocates future caches) and dry-run before passing `--yes`.
- Require explicit approval for broad pruning.

```bash
hf cache ls
hf cache prune --dry-run
hf cache rm <repo-or-rev> --dry-run
```

### 4. Upload privately

- Confirm repo, visibility, and license first.
- Always pass `--private` on `repos create`, `upload`, and `buckets create` because missing targets inherit org or account public defaults.
- Preview `hf sync --dry-run`, require explicit approval for `--delete`, and verify via `hf models info` or `hf repos ls`.

```bash
hf repos create <owner>/<repo> --private
hf upload <owner>/<repo> ./artifacts --private
hf sync ./artifacts <owner>/<repo> --dry-run
```

### 5. Gate paid compute and endpoints

- Preview jobs with `--dry-run` before billing.
- Pass secrets by name via `--secrets HF_TOKEN`, never `NAME=value` (`--pool` rejects `--secrets`).
- Isolate untrusted sandboxes with `--network none` or an allowlist, and avoid `--forward-hf-token`.
- Require explicit approval before public exposure (`--expose-public`, `hf jobs expose`, or `hf endpoints deploy --type public`).
- Apply the same spend gate to `hf sandbox` and hourly `hf endpoints deploy`, and tear them down when done.

```bash
hf jobs run --dry-run <image> <cmd>
# teardown after authorized runs:
hf jobs cancel <job-id>
hf sandbox kill <sandbox-id>
hf endpoints pause <endpoint-name>
```

## Gotchas

- **Use `hf`, never legacy `huggingface-cli`**: Pin `--revision <sha>` and audit any `trust_remote_code`.
- **Verify local bytes**: Check downloads against the pinned commit before loading.
- **Always pass `--dest` to `hf skills add`**: Omitting `--dest` symlinks into `.claude/skills`, skipping only when `.claude/skills` already resolves to `.agents/skills`.

```bash
hf cache verify <repo-id> --revision <sha> --fail-on-missing-files
```

## Official Skills

- **Audit immutable snapshots**: Follow [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md) for `huggingface/skills` instead of unpinned `hf skills add <name>`.
- **Install version-matched `hf-cli` explicitly**: Preview first, then target `.agents/skills`.

```bash
hf skills preview hf-cli
hf skills add hf-cli --dest .agents/skills
# update later:
hf skills update hf-cli --dest .agents/skills
```

## Documentation

- [hf CLI guide](https://huggingface.co/docs/huggingface_hub/en/guides/cli)
- [huggingface_hub releases](https://github.com/huggingface/huggingface_hub/releases)
- [huggingface/skills](https://github.com/huggingface/skills)
- [orchestration-and-competitions](../../mlops/references/orchestration-and-competitions.md)
- [python/foundation](../../python/references/foundation/GUIDE.md)
