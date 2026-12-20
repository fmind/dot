---
name: mlops
description: "ML/MLOps, KPI/A-B analytics: Polars, Pandera, scikit-learn, LightGBM, PyTorch, vLLM, MLflow, marimo, Airflow, Kaggle."
---

# Python MLOps

Build ML workflows and statistical analyses from exploration to evaluated delivery, grounded in the reviewed MLOps repos below.

## Routing

### Guide selection and authority

- Load only the matching guide below (`marimo` for notebooks, `analytics` for KPI and A/B studies) while preserving existing project libraries and formats.
- Confirm compute and registry targets before running remote jobs or model promotions.

## Task guides

<!-- guides:start -->

- [analytics](references/analytics.md): Design and audit KPI analyses and A/B experiments: power, SRM, bias, causality, uncertainty.
- [gpu-and-serving](references/gpu-and-serving.md): PyTorch CUDA/CPU uv indexes, safetensors, and bounded vLLM GPU serving.
- [marimo](references/marimo.md): Reactive marimo Python notebooks and apps, export, and agent pairing.
- [ml-jobs](references/ml-jobs.md): Package notebooks into typed ML jobs and MLOps reference architectures.
- [mlflow](references/mlflow.md): Track MLflow experiments, lineage, and GenAI evals, and evaluate, alias-promote, or roll back models.
- [orchestration-and-competitions](references/orchestration-and-competitions.md): Airflow DAGs with astro and Kaggle downloads, kernels, and submissions.
- [polars](references/polars.md): Polars lazy tabular pipelines with handoffs to Pandera, scikit-learn, and DuckDB.
- [training](references/training.md): Pandera schema validation, leakage checks, and scikit-learn pipelines.

<!-- guides:end -->

## Documentation

- Companion skills: [python](../python/SKILL.md), [sql](../sql/SKILL.md), [databricks](../cloud-ops/references/databricks/GUIDE.md), [hf](../cloud-ops/references/hf.md).
- Reference snapshots (reviewed 2026-09-16; legacy architecture only, new packages use [foundation](../python/references/foundation/GUIDE.md) + [ml-jobs](references/ml-jobs.md)):
  - [mlops-coding-course](https://github.com/fmind/mlops-coding-course/tree/bc4b9a1ac2c51385253ca73c65c0e83f08ba44e7) (CC BY 4.0), [mlops-coding-skills](https://github.com/fmind/mlops-coding-skills/tree/4a146e6c4d4768554a546e161c9fdad80ff2c619) (MIT), [cookiecutter-mlops-package](https://github.com/fmind/cookiecutter-mlops-package/tree/68cb3f1d34f3edc3ca6bd41afda84fb2216e1ebd) (MIT), and [mlops-python-package](https://github.com/fmind/mlops-python-package/tree/a8a6ab1a4a479c72f8eb989b4390cae42995f751) (MIT).
