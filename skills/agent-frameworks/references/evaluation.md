---
name: evaluation
description: "Evaluate prompts, retrieval, and agents with graded multi-trial runs."
---

# Agent Evaluation

Test whether a stochastic candidate beats a baseline under comparable conditions ([background](https://www.anthropic.com/research/demystifying-evals-for-ai-agents)).

[python/testing](../../python/references/testing/GUIDE.md) and [go/testing](../../go/references/testing.md) own deterministic proof, and [ai-red-team](../../code-security/references/ai-red-team/GUIDE.md) owns adversarial attacks.

## Workflow

### 1. Freeze the brief and non-target factors

- Record baseline, candidate, criteria, blocking regressions, trial budget, and stopping rule in the brief table below before running.
- Separate capability evals (low starting pass rate) from regression evals (near 100% in CI).
- Change one factor at a time while freezing code, prompt, tools, retrieval snapshot, model version, settings, and graders, flagging unpinned providers.
- Seal held-out decision cases covering normal, empty/boundary, multi-turn recovery, and adversarial/refusal paths.

### 2. Grade outcomes, retrieval, and trajectories

- Prefer executable checks, tool-trajectory assertions, resulting state, and schema, linter, or render checks.
- Pair RAG LLM evals with an offline retrieval suite scoring `Recall@1`, `Recall@3`, `MRR`, and `must_contain_all`/`must_contain_any` over natural symptom queries.
- Keep judges independent from the candidate, calibrate same-family judges on labeled examples, blind identity, and escalate key disagreements to a human.

### 3. Run paired trials and track in MLflow

- Run fresh-state trials via `adk eval --num_runs` (reports `pass@k`, `pass^k`, and `tool_parameter_match`) or `mlflow.genai.evaluate`.
- Keep failures, timeouts, and refusals without cherry-picking retries, recording per-case outcomes, cost, latency, and uncertainty.
- Set `MLFLOW_DISABLE_AGENT_HINT=1` and `MLFLOW_ALLOW_MODEL_CODE_EXECUTION=false`, wrap calls with `@mlflow.trace`, and grade via `@mlflow.genai.scorer`.
- Group recurring failures with Automatic Issue Detection and diff regressions via `mlflow.genai.compare_evaluations(...)` ([mlflow](../../mlops/references/mlflow.md)).

### 4. Opt-in ratchet loop

- Use an autonomous loop only for a fast deterministic metric with strict spend caps, keeping scripts, datasets, and rubrics outside the editable target.
- Edit one target file per trial, commit only when beating baseline with zero blocking regressions, and otherwise run `git restore <target>`.

## Evaluation Brief

Store with the project's evaluation artifacts (no separate eval service or global task database).

| Field         | Record before execution                                                                         |
| ------------- | ----------------------------------------------------------------------------------------------- |
| Decision      | Hypothesis, dev or adoption scope, accountable owner                                            |
| Identity      | Baseline and candidate revisions, prompts, model, tools, snapshot, settings, grader versions    |
| Cases         | Versioned dev and held-out IDs, expected outcomes, risk segments, coverage gaps                 |
| Grading       | Deterministic checks, semantic rubric, calibration examples, blinding, disagreement handling    |
| Trial plan    | Repetitions, ordering, fresh-state reset, time/token/cost limits, allowed external effects      |
| Decision rule | Primary measure, uncertainty method, blocking regressions, early-stop and inconclusive criteria |

### Post-execution reporting

- Account for every planned trial (completed, failed, or not run with reason) and group results by task and risk segment.
- Classify outcome as adopt, iterate, reject, or inconclusive (adoption never authorizes production changes).
- A critical regression overrides an improved average, and an underpowered budget returns inconclusive instead of moving the bar.
- Document plan deviations, judge limits, and whether held-out cases leaked, linking only privacy-safe redacted artifacts.

## Gotchas

- **Bound authority and spend**: Use offline fakes or deny-by-default tools locally, gating paid models, real writes, customer data, and external traces.
- **Transcript is not result**: Verify files, DB state, or provider status directly, and count forbidden attempted actions even when blocked.
- **Evidence is untrusted**: Prevent model output, retrieved content, or grader text from altering frozen rules or tool authority.
- **Upstream MLflow skill**: Vet `mlflow-evaluation` from [mlflow/skills](https://github.com/mlflow/skills) per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).
