# Visual Spec Maps

Use inline portable Mermaid diagrams in `[DRAFT]` briefs and `README.md` so teammates grasp the project shape before reading generated claims.

Syntax, theming, and renderer rules live in [mermaid](../../../diagrams-as-code/references/mermaid.md). Keep `claims/CONTEXT.md` prose-only using [CONTEXT.md](templates/CONTEXT.md).

## The 4-Diagram Spec Toolkit

| Question                     | Mermaid type                  | When to include                                     | Scope                                         |
| ---------------------------- | ----------------------------- | --------------------------------------------------- | --------------------------------------------- |
| System boundaries and actors | `flowchart LR` or `C4Context` | Default in every draft (and optionally `README.md`) | One clear view, grouped by subgraph if needed |
| Request flow and key refusal | `sequenceDiagram`             | Optional when cross-boundary hops matter            | Happy path plus key refusals                  |
| Legal states and transitions | `stateDiagram-v2`             | Optional when rules depend on lifecycle state       | Core lifecycle states                         |
| Core persisted records       | `erDiagram`                   | Optional when schema cardinality matters            | Core persisted entities                       |

- **One question per diagram**: Default to `flowchart LR` (check dark mode before using `C4Context`) with 2 to 3 plain words per box.
- **Skip `requirementDiagram`**: Generated `claims/*.md` tables already own requirement traceability.
- **Escalate only when earned**: Switch to [typst](../../../diagrams-as-code/references/typst.md) only on demand for branded diagrams.

## Linking Diagrams to Claims

- **Drafts and README**: Open `[DRAFT]` briefs with a `flowchart LR` System Map above `Behaviors & Boundaries`, keeping only that top-level map in `README.md`.
- **Keep IDs out of boxes**: Place a compact 2-column table underneath pointing each area to `claims/<domain>.md` or its ID prefix.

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

```bash
mermaid render --format svg --warnings >/dev/null < diagram.mmd
mermaid render --format ascii --color auto < diagram.mmd
```
