---
name: hf
description: "Operate Hugging Face models, datasets, Spaces, jobs: hf."
---

# Hugging Face CLI Guardrails

Pin `pypi:huggingface_hub` per project (not installed globally in `fmind/dot`).

`fmind/dot` exports `HF_HUB_DISABLE_TELEMETRY=1` and `HF_HUB_DISABLE_UPDATE_CHECK=1`, so set them on unconfigured hosts.

## Auth and Scoping

- **Use `hf`, not `huggingface-cli`**: Verify identity via `hf auth whoami` (never `hf auth token`), pin `--revision <sha>`, check `dot doctor --headroom` before downloads, and audit `trust_remote_code`.
- **Always pass `--private`**: `repos create`, `upload`, and `buckets create` inherit public org defaults when omitted.
- **Gate paid compute and deletes**: Preview `hf cache prune`, `hf sync`, and `hf jobs run` with `--dry-run`, and get approval for public endpoints or `--delete`.
- **Scope job secrets**: Pass secrets by name (`--secrets HF_TOKEN`) and avoid `--forward-hf-token`.

## Official Skills

- Audit immutable `huggingface/skills` snapshots per [vendor-skills](../../agent-harnesses/references/vendor-skills.md) instead of unpinned `hf skills add`, passing `--dest .agents/skills` when installing `hf-cli` (omitting it symlinks into `.claude/skills`).

## Documentation

- [hf CLI guide](https://huggingface.co/docs/huggingface_hub/en/guides/cli)
- [huggingface/skills](https://github.com/huggingface/skills)
