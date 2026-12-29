---
name: mlflow
description: "Track MLflow experiments, lineage, and GenAI evals, and evaluate, alias-promote, or roll back models."
---

# MLflow Tracking, Registry & Model Delivery

Reuse the project's tracker and registry authority.

Local notebooks never authorize uploading data, registering models, moving production aliases, or deploying services.

## Tracking

### Installs and serialization

- Install `mlflow-skinny` in training workers, agents, and remote clients, reserving full `mlflow` for local SQLite tracking, UI, or serving hosts.
- Set `MLFLOW_ALLOW_MODEL_CODE_EXECUTION=false` and `serialization_format="skops"` (with `skops_trusted_types` as needed) to block pickle execution.

### Stores and logging hygiene

- Default to `sqlite:///mlflow.db` plus a Git-ignored artifact dir because `./mlruns` is rejected unless `MLFLOW_ALLOW_FILE_STORE=true` is set for legacy repos.
- Run `mlflow migrate-filestore` only as a separate rehearsed migration, and keep locks patched via `uv audit`.
- Disable unneeded autolog capture, and never log raw rows, resolved configs, env dumps, whole dirs, or PII-bearing URIs.
- Log commit SHA, dirty flag, lockfile, data digest, split policy, and seeds, then read back stored status, metrics, and artifacts.

### GenAI evals and hints

- Set `MLFLOW_DISABLE_AGENT_HINT=1`, and follow [vendor-skills](../../agent-harnesses/references/vendor-skills.md) for any upstream skill installs.
- Use `@mlflow.trace`, `@mlflow.genai.scorer`, `mlflow.genai.evaluate(...)`, and `mlflow.genai.compare_evaluations(...)` per [evaluation](../../agent-frameworks/references/evaluation.md).
- Redact raw secrets and PII before logging traces or eval datasets.

## Registry & Promotion

- Separate artifact logging from registration and alias moves, resolving `models:/<name>@<alias>` once and recording the exact version number.
- Never pick `@latest` or promote before evaluating per [MLflow Registry aliases](https://mlflow.org/docs/latest/ml/model-registry/workflow/).
- Abort on missing metrics or failed champion-vs-challenger thresholds, and record the prior alias version before pointing and reading back.
- Keep older versions and artifacts intact, bundle preprocessing with inference, and cap batch sizes and timeouts with a degraded fallback.
