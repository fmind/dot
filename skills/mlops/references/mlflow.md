---
name: mlflow
description: "Track MLflow experiments, lineage, and GenAI evals, and evaluate, alias-promote, or roll back models."
---

# MLflow Tracking, Registry & Model Delivery

Reuse the project's tracker and registry authority.

Local notebooks never authorize uploading data, registering models, moving production aliases, or deploying services.

## Tracking & GenAI evals

- **Installs**: Install `mlflow-skinny` in training workers and clients (full `mlflow` only for local SQLite UI/serving).
- **Model safety**: Disable arbitrary code execution (`MLFLOW_ALLOW_MODEL_CODE_EXECUTION=false`) and serialize with `skops` instead of `pickle`.
- **Stores**: Default to `sqlite:///mlflow.db` plus a Git-ignored artifact dir.
- **Logging hygiene**: Disable unneeded autolog capture and never log raw rows, env dumps, secrets, or PII.
- **Lineage**: Log commit SHA, dirty flag, lockfile, data digest, split policy, and seeds, then read back stored status, metrics, and artifacts.
- **GenAI evals**: Use `@mlflow.trace`, `@mlflow.genai.scorer`, and `mlflow.genai.evaluate(...)` per [evaluation](../../agent-frameworks/references/evaluation.md), redacting secrets and PII.

## Registry & promotion

- Separate artifact logging from registration and alias moves, resolving `models:/<name>@<alias>` once and recording the exact version number (never `@latest`).
- Abort on missing metrics or failed champion-vs-challenger thresholds, and record the prior alias version before moving.
- Keep older versions intact and bundle preprocessing with inference.
