---
name: mlflow
description: "Track MLflow experiments, lineage, and GenAI evals, and evaluate, alias-promote, or roll back models."
---

# MLflow Tracking, Registry & Model Delivery

Reuse the project's tracker and registry authority.

Local notebooks never authorize uploading data, registering models, changing production aliases, or deploying services.

## Tracking

### Installs and serialization

- Install lightweight `mlflow-skinny` in training workers, agents, and remote-tracking clients.
- Reserve full `mlflow` for local SQLite tracking, UI, or model-serving hosts, keeping locks patched via `uv audit`.
- Use `serialization_format="skops"` (with `skops_trusted_types` when needed) to avoid pickle or cloudpickle on scikit-learn models.

### Stores and logging hygiene

- Default to `sqlite:///mlflow.db` plus a Git-ignored artifact directory because `./mlruns` file stores are rejected unless `MLFLOW_ALLOW_FILE_STORE=true` is set for legacy repos.
- Run `mlflow migrate-filestore` only as a separate rehearsed migration.
- Disable unneeded autolog capture, and never log raw rows, resolved configs, env dumps, whole directories, or PII-bearing lineage URIs.
- Log commit SHA, dirty flag, lockfile, data digest, split policy, and seeds, then query back stored run status, metrics, and artifacts (using a disposable SQLite file in integration tests).

```bash
# separate rehearsed migration from legacy file store:
mlflow migrate-filestore
```

### GenAI evals and hints

- Set `MLFLOW_DISABLE_AGENT_HINT=1`, and follow [vendor-skills](../../agent-harnesses/references/vendor-skills.md) for any vendor skill installs.
- Use `@mlflow.trace`, `@mlflow.genai.scorer`, `mlflow.genai.evaluate(...)`, and `mlflow.genai.compare_evaluations(...)` per [evaluation](../../agent-frameworks/references/evaluation/GUIDE.md), redacting raw secrets and PII.

## Registry & Promotion

- Separate artifact logging from registration and alias moves, resolving `models:/<name>@<alias>` once and recording the exact version number.
- Never pick `@latest` or promote before evaluating per [MLflow Registry aliases](https://mlflow.org/docs/latest/ml/model-registry/workflow/), aborting on missing metrics or failed champion-vs-challenger thresholds.
- Record the prior alias version, point the alias to the evaluated version, and read it back without deleting older versions or artifacts.
- Bundle preprocessing with inference, cap batch sizes and timeouts, define a safe fallback on degraded health, and gate retraining through explicit evaluation.

## Documentation

- [MLflow tracking](https://mlflow.org/docs/latest/ml/tracking/)
- [File store migration](https://mlflow.org/docs/latest/self-hosting/migrate-from-file-store)
- [Model registry](https://mlflow.org/docs/latest/ml/model-registry/)
- [MLflow evaluation](https://mlflow.org/docs/latest/ml/evaluation/)
- [MLflow releases](https://github.com/mlflow/mlflow/releases)
- [python](../../python/SKILL.md)
- [containerize](../../infra/references/containerize/GUIDE.md)
- [cloud-run](../../gcloud/references/cloud-run/GUIDE.md)
