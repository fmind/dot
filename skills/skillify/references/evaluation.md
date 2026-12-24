# Evaluation, Catalog Review, and Adoption Probing

Use data and isolated behavioral probes together before adding, merging, or pruning skills.

## Workflow

### 1. Check startup context budgets

- Run `dot context` with `--details --check` to inspect global and local discovery token budgets, duplicate names, and on-demand file sizes.
- Review each skill's `description` trigger against real prompts and neighboring skills so discovery tokens earn their cost.

```bash
dot context --source . --project . --details --check
```

### 2. Decide whether to trim, merge, or retire

- **High-token or frequently edited skills**: Trim model-known basics aggressively, tighten visual or security defaults, and match current tool versions.
- **Overlapping or low-value skills**: Inspect description triggers and overlap with neighboring owners per [package-rules.md](package-rules.md).
- **Thin unused siblings**: Merge them or demote to `.agents/skills/` or a plain `references/` note to cut discovery overhead.
- **Over-budget files**: Move deep edge cases into `references/` to meet the token ceilings in [package-rules.md](package-rules.md#structure-budgets-and-authoring).

### 3. Probe adoption and trigger fit

- **Direct trigger**: Send a prompt matching `description` wording naturally and confirm the skill loads and runs end to end.
- **Neighbor disambiguation**: Send a prompt near an adjacent owner (`draft` vs `write`, `write` vs `diagrams-as-code`, or `docs` vs `humanize`) and confirm the right owner wins.
- **Negative control**: Send a generic task needing no specialized skill and confirm zero false loads.
- **Major overhauls**: Expand to `12–20` probes across explicit, implicit, neighbor, and no-skill cases on real binaries (`go`, `typst`, `pytest`, `uv`) and note unavailable host checks separately.
