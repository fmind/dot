---
name: orchestration-and-competitions
description: "Airflow DAGs with astro and Kaggle downloads, kernels, and submissions."
---

# Orchestration and Competitions

Pin project-specific workflow CLIs (`astro`, `kaggle`) in the project `mise.toml` or `uv` environment rather than globally (`ASTRO_TELEMETRY_DISABLED=1`, `uv run kaggle`).

## Apache Airflow (`astro`)

### 1. Check headroom and version

- Run `dot doctor --headroom` before container pulls.
- Match Airflow 3 (`airflow.sdk` `dag`/`task`/`DAG`, `--api-server`/`--dag-processor`, `ruff check --select AIR3`) vs Airflow 2 (`--webserver`).

### 2. Validate locally and clean up

- Run local checks without a browser, inspect logs with `astro dev logs --scheduler` or `--api-server`, and restart after `requirements.txt` or `Dockerfile` edits.
- Preview `astronomer/agents` vendor skills per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md) without duplicating guidance owned by `mlops`.

```bash
astro dev start --no-browser
astro dev parse
astro dev pytest
astro dev run tasks test <dag_id> <task_id>
astro dev stop
```

## Kaggle (`kaggle`)

### 1. Verify auth, rules, and download bounds

- Authenticate via `kaggle auth login` (OAuth), `KAGGLE_API_TOKEN`, or `~/.kaggle/kaggle.json` without printing tokens.
- Check submission limits and accept competition rules in the browser before downloading into gitignored `data/`.

```bash
kaggle competitions submission-limits <slug> --json
kaggle competitions download <slug> -p data/ --unzip
kaggle datasets download <owner>/<name> -p data/ --unzip
```

### 2. Check deadlines, audit kernels, and gate submissions

- Audit `kernel-metadata.json` (`is_private: true`, internet, accelerator, `-t` timeout, `--no-run`, `kaggle quota`) before an authorized kernel push.
- Require explicit authorization before submitting because submissions consume daily caps and exit non-zero on scoring failures.
- Keep `kaggle datasets create` private unless `--public` is approved, and strip import-time `Warning:` lines before JSON parsing.

```bash
kaggle competitions pages list <slug> --page-name timeline
kaggle kernels push -p <dir>
# only after explicit authorization:
kaggle competitions submit <slug> -f submission.csv -m "<msg>" --wait 900
```

## Documentation

- [Astronomer CLI](https://www.astronomer.io/docs/cli)
- [Airflow Docs](https://airflow.apache.org/docs/)
- [Kaggle CLI](https://github.com/Kaggle/kaggle-cli)
- [Kaggle API](https://www.kaggle.com/docs/api)
