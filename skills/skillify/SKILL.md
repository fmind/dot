---
name: skillify
description: "Promote lessons to checks, skills, or AGENTS.md. Author skills and trim docs/prompts/configs for tokens."
---

# Skillify

Capture reusable workflows as skills/guides, extract `AGENTS.md` procedures, and route durable session lessons to one canonical owner via [lesson-learned](references/lesson-learned.md).

## Workflow

### 1. Route before writing

- Run [lesson-learned](references/lesson-learned.md) first for corrections or decisions, preferring deterministic checks, tests, or defaults over prose.
- Inspect neighboring skills before creating a new one, and extend an existing owner unless the trigger is distinct ([admission rule](references/package-rules.md#categories-and-scope)).

```bash
rg -m1 '^description:' ~/.agents/skills/*/SKILL.md .agents/skills/*/SKILL.md
```

### 2. Choose scope

- Put global reusable skills in `skills/<name>/` (linked via `dot-skills`) and repo-only skills in `.agents/skills/<name>/` ([project-setup](../agent-harnesses/references/project-setup.md)).
- Keep personal defaults in global `AGENTS.md`, keep repo invariants in project `AGENTS.md`, and extract procedures via [docs/repository](../docs/references/repository/GUIDE.md).

### 3. Author from template

- Start from [skill.md](templates/skill.md) and follow [package rules](references/package-rules.md) with a model-delta filter.
- Keep frontmatter to `name` and `description`, push heavy checklists into `references/`, and vendor external skills via [vendor-skills](../agent-harnesses/references/vendor-skills.md).

### 4. Validate and probe

- Run repo skill checks and verify behavior per [evaluation](references/evaluation.md), then report path, description, and scope.

```bash
mise run check:skills
# outside fmind/dot:
gh skill publish --dry-run .agents/skills
```

## Task guides

<!-- guides:start -->

- [lesson-learned](references/lesson-learned.md): Turn session corrections and decisions into minimal edits to checks, skills, AGENTS.md, or decision logs.
- [trim](references/trim.md): Trim docs, prompts, skills, or configs to cut tokens, keeping behavior.

<!-- guides:end -->

## Documentation

- [Agent Skills specification](https://agentskills.io/specification)
- [gh skill](https://cli.github.com/manual/gh_skill)
- [Evaluation and load metrics](references/evaluation.md)
- Companion skills: [humanize](../humanize/SKILL.md) (external prose style).
