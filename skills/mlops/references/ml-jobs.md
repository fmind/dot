---
name: ml-jobs
description: "Package notebooks into typed ML jobs and MLOps reference architectures."
---

# Package ML Jobs

Start new ML packages from the [Python foundation](../../python/references/foundation/references/bootstrap.md) and layer [settings.py](../templates/settings.py) at `src/<package>/settings.py`, [pipeline.py](../templates/pipeline.py) at `src/<package>/pipeline.py`, and [test_pipeline.py.template](../templates/test_pipeline.py.template) at `tests/test_pipeline.py` (substituting `<package>` in `test_pipeline.py` imports). Consult [sources](../SKILL.md#documentation) only for architecture patterns from legacy reference repos, extend existing projects in place, and omit `pandera[polars]` if using pure-Polars schema assertions ([polars](polars.md)).

## Workflow

### 1. Install dependencies and validate config before side effects

- Load and deep-merge YAML layers via `YamlConfigSettingsSource` in [Pydantic Settings](../../python/references/pydantic.md), applying explicit CLI `key=value` overrides last.
- Validate strictly (`extra="forbid"`, constrained ranges with `allow_inf_nan=False` on unbounded floats, zero code or expression evaluation), and start tracking, allocate compute, or write outputs only after validation passes.

```bash
UV_MALWARE_CHECK=1 uv add --preview-features malware-check polars 'pandera[polars]' scikit-learn 'pydantic-settings[yaml]' pydantic
```

### 2. Separate effectful tasks and prevent leakage

- Keep dataset-wide fitted transforms inside a scikit-learn `Pipeline`, and evaluate metrics exclusively on holdout splits via `JobConfig` fields.
- Keep training, tuning, evaluation, inference, and promotion distinct, preserve warnings and non-zero exits, and never log `locals()`.

## Documentation

- [Pydantic Settings YAML](https://docs.pydantic.dev/latest/concepts/pydantic_settings/#other-settings-source)
- [pydantic-settings releases](https://github.com/pydantic/pydantic-settings/releases)
- Companion skills: [testing](../../python/references/testing/GUIDE.md), [argparse](../../python/references/argparse/GUIDE.md), [mise](../../mise/SKILL.md).
