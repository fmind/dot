---
name: mlops
description: "ML/MLOps, KPI/A-B analytics: Polars, Pandera, scikit-learn, LightGBM, PyTorch, vLLM, Hugging Face, MLflow, marimo."
---

# Python MLOps

Build ML workflows and statistical analyses from exploration to evaluated delivery.

## Routing

- Load only the matching guide below while preserving existing project libraries and formats.
- Compiled ML wheels (`torch`, `lightgbm`, `vllm`, `mlflow`) can trail the newest Python minor.
- Verify wheel availability when picking a Python minor and `no-build = true`.
- Confirm compute and registry targets before running remote jobs or model promotions.

## Task guides

<!-- guides:start -->

- [analytics](references/analytics.md): Audit KPI analyses and A/B studies: evidence scope, UTC snapshot bounds, row attrition, and reproducible stack.
- [gpu-and-serving](references/gpu-and-serving.md): Configure PyTorch CUDA/CPU uv indexes, safetensors, Hugging Face CLI, and bounded vLLM GPU serving.
- [marimo](references/marimo.md): Build reactive marimo Python notebooks and apps with clean Ruff overrides and safe exports.
- [mlflow](references/mlflow.md): Track MLflow experiments, lineage, and GenAI evals, and evaluate, alias-promote, or roll back models.
- [polars](references/polars.md): Build Polars lazy tabular pipelines with handoffs to Pandera, scikit-learn, and DuckDB.
- [training](references/training.md): Package typed ML jobs, validate Pandera schemas, prevent leakage, and train scikit-learn/GBDT pipelines.

<!-- guides:end -->

## Documentation

- [python](../python/SKILL.md)
- [sql](../sql/SKILL.md)
- [databricks](../cloud-ops/SKILL.md#databricks)
