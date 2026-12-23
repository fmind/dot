<!-- Authoring starter: replace every {{...}} value, keep this guide to 1 or 2 pages of stable shape without volatile filenames or line numbers, and remove optional sections when unused. -->

# Architecture

{{One-sentence summary of what the system does and its primary boundary.}}

## System Map

```mermaid
flowchart LR
  accTitle: {{Project}} system map
  accDescr: {{Caller}} invokes {{Core}}, which reads and writes {{State}} and calls {{External}}.
  Caller["{{Caller}}"] --> Core["{{Core}}"]
  Core --> State["{{State}}"]
  Core --> External["{{External}}"]
```

## Package Map

| Path           | Responsibility                      | Must not break            |
| -------------- | ----------------------------------- | ------------------------- |
| `{{path/one}}` | {{Stable role in one short phrase}} | {{Key invariant or seam}} |
| `{{path/two}}` | {{Stable role in one short phrase}} | {{Key invariant or seam}} |

## Trust Boundaries & Invariants

- **{{Input validation}}**: {{Where untrusted input is parsed and rejected before reaching core logic.}}
- **{{Secrets and network}}**: {{Where credentials enter and which outbound boundaries are allowed.}}
- **{{State and persistence}}**: {{What owns mutable state and guarantees safe writes or rollback.}}

<!-- Optional: uncomment links that exist in this repository.
## Related

- [Decisions](decisions/)
- [Behavioral claims](../claims/README.md)
-->
