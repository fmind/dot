# Project Context

Summarize what this project does, who calls it, and what single outcome it guarantees in 1 or 2 plain sentences.

## System Map

```mermaid
flowchart LR
  accTitle: Project system map
  accDescr: Caller sends requests to Core Service, which persists data in State Store and integrates with External API.
  Caller["Caller"] --> Service["Core Service"]
  Service --> Store["State Store"]
  Service --> External["External API"]
```

| Area           | Claims                      |
| -------------- | --------------------------- |
| Core Service   | `claims/core.md` (`CORE-*`) |
| Access control | `claims/auth.md` (`AUTH-*`) |

## Lifecycle or Flow (Optional)

Swap this state diagram for a `sequenceDiagram` when request hops matter more than state, or delete this section if the System Map is sufficient.

```mermaid
stateDiagram-v2
  accTitle: Record lifecycle
  accDescr: Records move from Draft to Active, then to Closed or Rejected.
  [*] --> Draft
  Draft --> Active : approve
  Draft --> Rejected : refuse
  Active --> Closed : complete
  Closed --> [*]
  Rejected --> [*]
```

## Boundaries and Non-Goals

- **In scope**: List the core capabilities this repository owns.
- **Out of scope**: List neighboring concerns intentionally excluded here.
- **Trust boundaries**: Note authentication, secret handling, and untrusted input boundaries.
- **Key assumptions**: Record cross-claim invariants and environment assumptions that tests rely on.
