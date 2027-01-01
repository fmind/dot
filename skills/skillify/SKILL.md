---
name: skillify
description: "Promote lessons to checks, skills, or AGENTS.md. Author skills and trim docs/prompts/configs for tokens."
---

# Skillify

Capture reusable workflows as skills or guides, extract `AGENTS.md` procedures, and route durable session lessons to one canonical owner via [lesson-learned](references/lesson-learned.md) ([Agent Skills spec](https://agentskills.io/specification)).

## Workflow

### 1. Route before writing

- Run [lesson-learned](references/lesson-learned.md) first for corrections or decisions, preferring deterministic checks, tests, or defaults over prose.
- Inspect neighboring skills before creating a new one, extending an existing owner unless the trigger is distinct.

```bash
rg -m1 '^description:' ~/.agents/skills/*/SKILL.md .agents/skills/*/SKILL.md
```

### 2. Choose scope

- Default to repo-local `.agents/skills/<name>/` per [project-setup](../agent-harnesses/references/project-setup.md), promoting to a global catalog only for recurring cross-repo triggers and real deltas.
- Keep personal defaults in global `AGENTS.md`, keep repo invariants in project `AGENTS.md`, and extract procedures via [docs/repository](../docs/references/repository.md).

### 3. Author from template

- Start from [skill.md](templates/skill.md) with a model-delta filter: keep non-obvious flags, quirks, security bounds, and structure-only templates while dropping textbook basics and `--help`, linter-rule, or task-catalog mirrors.
- Keep root `SKILL.md` compact with capability-phrased `description`, push heavy checklists into `references/`, keep templates under `templates/` free of workstation-only `dot` dependencies, link every resource transitively, and vendor external skills via [vendor-skills](../agent-harnesses/references/vendor-skills.md).

### 4. Validate and check triggers

- Run the repo's skill validation gate, check neighboring `description:` lines for trigger overlap, and run a targeted live trigger spot-check only when fixing a real routing collision.
- For publishable standalone skill repos or product repos shipping user-facing skills (`skills/<slug>/SKILL.md` with `license:`), avoid tracked `.agents/skills/` when standard global skills suffice and dry-run from the repo root.

```bash
gh skill publish --dry-run <repo-root>
```

## Task guides

<!-- guides:start -->

- [lesson-learned](references/lesson-learned.md): Turn session corrections and decisions into minimal edits to checks, skills, AGENTS.md, or decision logs.
- [trim](references/trim.md): Trim docs, prompts, skills, or configs to cut tokens, keeping behavior.

<!-- guides:end -->

## Documentation

- [humanize](../humanize/SKILL.md)
- [agent-harnesses/vendor-skills](../agent-harnesses/references/vendor-skills.md)
