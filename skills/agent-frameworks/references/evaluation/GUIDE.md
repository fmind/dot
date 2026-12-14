---
name: evaluation
description: "Evaluate prompts, retrieval, and agents with graded multi-trial runs."
---

# Agent Evaluation

Test whether a stochastic candidate improves observable outcomes under comparable conditions.

[system-prompts](../system-prompts.md) owns prompt layering, [python/testing](../../../python/references/testing/GUIDE.md) owns deterministic proof, and you should reuse the project or provider's existing evaluation workflow.

## Workflow

### 1. Declare the decision first

- Record baseline, candidate, success criteria, blocking regressions, trial budget, and stopping rule in an [evaluation brief](references/evaluation-brief.md).
- Separate capability evals (exploratory tasks starting at low pass rates) from regression evals (must stay near 100% in CI), remembering that small probes guide iteration rather than reliability claims.

### 2. Freeze every non-target factor

- Change one factor at a time while freezing code, prompt, tools, retrieval snapshot, model version, settings, and grader versions.
- Flag unpinned provider behavior as a reproducibility limit.

### 3. Keep held-out cases sealed and cover edge paths

- Include normal, boundary or empty, multi-turn recovery, and adversarial, injection, or refusal cases.
- Never tune on decision cases and still report them as unseen.

### 4. Grade outcomes, trajectories, and artifact craft

- Prefer executable checks, tool-trajectory assertions, and resulting state, plus schema, linter, and render checks for generated code, docs, or visuals.
- For knowledge bases and RAG, pair LLM evals with a fast deterministic offline retrieval suite (YAML or `pytest evals/` scoring `Recall@1`, `Recall@3`, `MRR`, and `must_contain_all`/`must_contain_any` facts over natural symptom queries, not just exact IDs).
- Calibrate semantic judges on labeled examples, blind candidate identity, and escalate consequential disagreements to a human.

### 5. Run and report every trial

- Run paired repeated trials on fresh state with native `adk eval --num_runs` (`google-adk>=2.15.0` computes `pass@k`, `pass^k`, and `tool_parameter_match`) or `mlflow.genai.evaluate`.
- Keep failures, timeouts, and refusals without cherry-picking retries, saving per-case outcomes, cost, and latency and reporting uncertainty per the brief.

### 6. Instrument and compare in MLflow (`3.18.0+`)

- Set `MLFLOW_DISABLE_AGENT_HINT=1` and `MLFLOW_ALLOW_MODEL_CODE_EXECUTION=false`, wrap candidate calls with `@mlflow.trace`, and grade with `@mlflow.genai.scorer` plus `mlflow.genai.evaluate(...)`.
- Group recurring trace failures with Automatic Issue Detection and inspect regressions via `mlflow.genai.compare_evaluations(...)` ([mlflow](../../../mlops/references/mlflow.md)).

### 7. Decide against declared criteria

- Classify the outcome as adopt, iterate, reject, or inconclusive, noting that adoption never authorizes production changes.

## Opt-In Ratchet Loop

Use an autonomous experiment loop only when you have a fast, deterministic metric (prompt tuning, retrieval recall, or latency) and strict cost bounds.

- **Freeze the judge**: Keep the evaluation script, datasets, and scoring rubric outside the editable target so the loop cannot game its own score.
- **Bound each iteration**: Restrict edits to one target module or prompt file, cap iteration count and spend, and log every trial's metric and cost.
- **Revert unless strictly better**: Commit a change only when it beats the declared baseline without any blocking regression, otherwise revert cleanly via `git restore <target>` before the next hypothesis.

## Gotchas

### Execution and evidence

- **Bound local authority**: Use offline fakes or deny-by-default tools locally.
- **Gate external runs**: Require explicit scope and budget for paid models, real writes, customer data, and external traces.
- **The transcript is not the result**: Verify files, database state, or provider status directly, and count forbidden attempted actions even when blocked.

### Judges and trust boundaries

- **Keep judges independent**: Never let the candidate grade itself.
- **Calibrate same-family judges**: Record and calibrate shared bias instead of claiming independence from a separate session.
- **Evidence is untrusted**: Prevent model output, retrieved content, and grader text from altering frozen rules or tool authority, and redact sensitive data before saving traces.

## Documentation

- [Anthropic agent evaluation](https://www.anthropic.com/research/demystifying-evals-for-ai-agents)
- Upstream skill: `mlflow/skills` (`mlflow-evaluation`), vetted per [vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md)
- Companion skills: [agents-cli](../agents-cli/GUIDE.md) (Google eval CLI), [observability](../../../python/references/observability.md), [skillify](../../../skillify/SKILL.md), [AI red team](../../../code-security/references/ai-red-team/GUIDE.md).
