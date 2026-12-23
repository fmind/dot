# Evaluation, Catalog Review, and Adoption Probing

Use data and isolated behavioral probes together before adding, merging, or pruning skills.

## Workflow

### 1. Measure real catalog usage

- Run `dot context loads` per [context-loads](../../dot-cli/references/context-loads.md) across local `agy`, Copilot CLI, and Pi sessions, reading only paths and timestamps while excluding bulk catalog reviews.
- Check `--json` fields `"created"` (`YYYY-MM-DD` or `null`) and `"is_new"` (`true`/`false`) so recent skills are not pruned as unused.
- Expect text mode to append `name(new:YYYY-MM-DD)` to unloaded recent skills.
- Account for repo-editing reads under `skills/<name>/...` in a dotfiles checkout, not only `~/.agents/skills/`.

```bash
dot context loads --days 30 --json
# Check startup discovery token budgets on every catalog edit:
dot context --source . --project . --details --check
```

### 2. Decide whether to trim, merge, or retire

- **Top-quartile loaded skills**: Trim model-known basics aggressively, tighten visual or security defaults, and match current tool versions.
- **Zero-load mature skills (`>30` days)**: Inspect description triggers and overlap with neighboring owners per [package-rules.md](package-rules.md).
- **Thin unused siblings**: Merge them or demote to `.agents/skills/` or a plain `references/` note to cut discovery overhead.
- **Over-budget files**: Move deep edge cases into `references/` to meet the token ceilings in [package-rules.md](package-rules.md#structure-budgets-and-authoring).

### 3. Probe adoption and trigger fit

- **Direct trigger**: Send a prompt matching `description` wording naturally and confirm the skill loads and runs end to end.
- **Neighbor disambiguation**: Send a prompt near an adjacent owner (`draft` vs `write`, `write` vs `diagrams-as-code`, or `docs` vs `humanize`) and confirm the right owner wins.
- **Negative control**: Send a generic task needing no specialized skill and confirm zero false loads.
- **Major overhauls**: Expand to `12–20` probes across explicit, implicit, neighbor, and no-skill cases on real binaries (`go`, `typst`, `pytest`, `uv`) and note unavailable host checks separately.
