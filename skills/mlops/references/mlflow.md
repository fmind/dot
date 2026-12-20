---
name: mlflow
description: "Track MLflow experiments, lineage, and GenAI evals, and evaluate, alias-promote, or roll back models."
---

# MLflow Tracking, Registry & Model Delivery

Reuse the project's tracker and registry authority. Local notebooks never authorize uploading data, registering models, changing production aliases, or deploying services.

## Tracking

- **Pick `mlflow-skinny>=3.18` for clients, full `mlflow>=3.18` for servers**: Install `mlflow-skinny>=3.18` (`~70 MB`, ~9x smaller and ~1.9x faster to import than full `mlflow`) in training workers, agents, and remote-tracking clients, reserving full `mlflow>=3.18` (`~646 MB`) for local SQLite tracking, UI, or model-serving hosts (`>=3.18` patches `3.16`–`3.17` scorer deserialization RCEs). Use `serialization_format="skops"` (with `skops_trusted_types` when needed) to avoid pickle/cloudpickle on scikit-learn models.
- **Use SQLite for local tracking stores**: Default to `sqlite:///mlflow.db` plus a Git-ignored artifact directory. MLflow `3.13+` rejects file stores (`./mlruns`) unless `MLFLOW_ALLOW_FILE_STORE=true` (legacy projects only), so run `mlflow migrate-filestore` only as a separate rehearsed migration.
- **Log explicitly, never bulk-dump**: Disable unneeded autolog capture (input examples, datasets, models, registration), and never log raw rows, resolved configs, env dumps, whole directories, or PII-bearing lineage URIs or parameters.
- **Record replay state and verify runs**: Log commit SHA plus dirty flag, lockfile, data digest, split policy, and seeds, and query back stored run status, metrics, and artifacts (integration tests use a disposable SQLite file, never a live DB copy).
- **Silence agent hints and wire GenAI evals**: Set `MLFLOW_DISABLE_AGENT_HINT=1` (vendor skill installs follow [vendor-skills](../../agent-harnesses/references/vendor-skills.md)). Use `@mlflow.trace`, `@mlflow.genai.scorer`, `mlflow.genai.evaluate(...)`, and `mlflow.genai.compare_evaluations(...)` for agent and LLM runs ([evaluation](../../agent-frameworks/references/evaluation/GUIDE.md)), redacting raw secrets and PII.

## Registry & Promotion

- **Separate write effects and evaluate an explicit version**: Keep artifact logging separate from registration and alias moves, resolve `models:/<name>@<alias>` once, and record the exact version number. Never pick `@latest` or promote before evaluating ([sources](../SKILL.md#documentation)), aborting promotion on missing metrics or failed champion-vs-challenger thresholds.
- **Promote with rollback**: Record the prior alias version, point the alias to the evaluated version, and read it back without deleting older versions or artifacts.
- **Serving parity, resilience, and drift gates**: Bundle preprocessing with model inference so online serving reuses training transforms, cap batch sizes and inference timeouts, define a deterministic safe fallback when confidence or health degrades, and route drift alerts and scheduled retraining through explicit evaluation and promotion.

## Documentation

- [MLflow tracking](https://mlflow.org/docs/latest/ml/tracking/)
- [File store migration](https://mlflow.org/docs/latest/self-hosting/migrate-from-file-store)
- [Model registry](https://mlflow.org/docs/latest/ml/model-registry/)
- [MLflow evaluation](https://mlflow.org/docs/latest/ml/evaluation/)
- [MLflow releases](https://github.com/mlflow/mlflow/releases)
- Companion skills: [python](../../python/SKILL.md), [containerize](../../infra/references/containerize/GUIDE.md), [cloud-run](../../gcloud/references/cloud-run/GUIDE.md).
