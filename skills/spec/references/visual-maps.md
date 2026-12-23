# Visual Spec Maps

Use inline portable Mermaid diagrams in `[DRAFT]` briefs and `README.md` so teammates grasp the project shape before reading generated claims.

Syntax, theming, and renderer details live in [mermaid](../../diagrams-as-code/references/mermaid/GUIDE.md). Keep `claims/CONTEXT.md` prose-only using [CONTEXT.md](../templates/CONTEXT.md).

## The 4-Diagram Spec Toolkit

| Question                     | Mermaid type                  | When to include                                     | Scope                                         |
| ---------------------------- | ----------------------------- | --------------------------------------------------- | --------------------------------------------- |
| System boundaries and actors | `flowchart LR` or `C4Context` | Default in every draft (and optionally `README.md`) | One clear view, grouped by subgraph if needed |
| Request flow and key refusal | `sequenceDiagram`             | Optional when cross-boundary hops matter            | Happy path plus key refusals                  |
| Legal states and transitions | `stateDiagram-v2`             | Optional when rules depend on lifecycle state       | Core lifecycle states                         |
| Core persisted records       | `erDiagram`                   | Optional when schema cardinality matters            | Core persisted entities                       |

### Anti-bloat rules

- **Answer one question per diagram**: Split unrelated concerns instead of merging boundaries, flows, and schemas into one canvas.
- **Keep labels plain**: Use 2 to 3 plain words per box and move flags, schemas, and claim IDs into tables below.
- **Skip `requirementDiagram`**: Generated `claims/*.md` tables already own requirement traceability without SysML boilerplate.
- **Escalate only when earned**: Stay on inline Mermaid by default and switch to [likec4](../../diagrams-as-code/references/likec4.md) or [typst](../../diagrams-as-code/references/typst.md) only on demand for interactive C4 portals or branded diagrams.

## Linking Diagrams to Claims

### Placement and ownership

- **Drafts**: Open `[DRAFT]` briefs with a `flowchart LR` System Map and optional `sequenceDiagram` or `stateDiagram-v2` views as needed above `Behaviors & Boundaries`.
- **Living context**: Keep `claims/CONTEXT.md` prose-only using [CONTEXT.md](../templates/CONTEXT.md) for boundaries, non-goals, and assumptions.
- **README entry point**: Keep only the top-level System Map in `README.md` when helpful so diagrams never duplicate.

### Domain-to-claims table

- **Keep IDs out of boxes**: Link components, flows, or states below the diagram so splitting or renaming tests never forces diagram edits.
- **Map by file or prefix**: Place a compact 2-column table underneath pointing each area to `claims/<domain>.md` or its ID prefix.

```mermaid
flowchart LR
  accTitle: System boundary map
  accDescr: Caller submits requests to Core Service, which reads and writes State Store and calls External API.
  Caller["Caller"] --> Service["Core Service"]
  Service --> Store["State Store"]
  Service --> External["External API"]
```

| Component    | Claims                        |
| ------------ | ----------------------------- |
| Core Service | `claims/core.md` (`CORE-*`)   |
| State Store  | `claims/store.md` (`STORE-*`) |
| External API | `claims/auth.md` (`AUTH-*`)   |

## Validation

### Local and CI checks

- **Validate manually**: Pipe any changed diagram block (or `.mmd` file) to the official `mermaid render` CLI with `--warnings` to catch syntax errors and v13 warnings.
- **Preview in terminal**: Pass `--format ascii --color auto` when checking flow readability without a browser or SVG viewer.

```bash
mermaid render --format svg --warnings >/dev/null < diagram.mmd
mermaid render --format ascii --color auto < diagram.mmd
```

## Documentation

- [spec](../SKILL.md)
- [CONTEXT.md template](../templates/CONTEXT.md)
- [mermaid](../../diagrams-as-code/references/mermaid/GUIDE.md)
- [diagrams-as-code](../../diagrams-as-code/SKILL.md)
- [likec4](../../diagrams-as-code/references/likec4.md)
