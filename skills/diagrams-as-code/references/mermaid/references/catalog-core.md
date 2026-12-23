# Core & Software Engineering Diagrams

Verified starter snippets for flow, interaction, structure, and lifecycle diagrams. Every `mermaid` block below passes Mermaid v13 validation with zero warnings.

## Compatibility

| Diagram              | GitHub / Zensical (v12) | v13 CLI (`svg` / `ascii`) |
| -------------------- | ----------------------- | ------------------------- |
| `flowchart`          | Yes                     | Yes                       |
| `swimlane`           | No (pre-render SVG)     | Yes                       |
| `sequenceDiagram`    | Yes                     | Yes                       |
| `classDiagram`       | Yes                     | Yes                       |
| `stateDiagram-v2`    | Yes                     | Yes                       |
| `erDiagram`          | Yes                     | Yes                       |
| `gitGraph`           | Yes                     | Yes                       |
| `journey`            | Yes                     | Yes                       |
| `zenuml`             | No (pre-render SVG)     | Yes                       |
| `requirementDiagram` | Yes                     | Yes                       |

## Flowchart (with v11+ node shapes)

Use `LR` for linear processes and `TD` for hierarchies. Prefer `@{ shape: ... }` for semantic shapes (`stadium`, `cyl`, `diamond`, `hex`, `doc`, `subprocess`).

```mermaid
flowchart LR
  accTitle: Request flow
  accDescr: API routes requests to cache or database.
  User@{ shape: stadium, label: "User" } --> API["API Gateway"]
  API --> Valid@{ shape: diamond, label: "Cached?" }
  Valid -->|yes| Cache@{ shape: cyl, label: "Redis Cache" }
  Valid -->|no| DB@{ shape: cyl, label: "Postgres" }
```

## Swimlane (`v13`)

Splits a flowchart into parallel responsibility lanes without manual subgraph styling.

```mermaid
swimlane LR
  subgraph Client
    Start["Submit"]
  end
  subgraph API
    Validate["Validate"]
    Save["Persist"]
  end
  Start --> Validate --> Save
```

## Sequence diagram

Never use bare `#` in labels (`Ticket #412` silently truncates to `Ticket`).

```mermaid
sequenceDiagram
  actor User
  participant API
  participant DB
  User->>API: POST /orders
  API->>DB: INSERT order 412
  DB-->>API: OK
  API-->>User: 201 Created
```

## Class diagram

```mermaid
classDiagram
  class Order {
    +string id
    +total() float
  }
  class LineItem {
    +int qty
  }
  Order "1" *-- "1..*" LineItem : contains
```

## State diagram

```mermaid
stateDiagram-v2
  [*] --> Draft
  Draft --> Review : submit
  Review --> Approved : approve
  Review --> Draft : reject
  Approved --> [*]
```

## Entity-relationship diagram

```mermaid
erDiagram
  CUSTOMER ||--o{ ORDER : places
  ORDER ||--|{ LINE_ITEM : contains
  CUSTOMER {
    string id PK
    string email
  }
  ORDER {
    string id PK
    string status
  }
```

## Git graph

```mermaid
gitGraph
  commit id: "init"
  branch feat/mermaid
  checkout feat/mermaid
  commit id: "docs"
  checkout main
  merge feat/mermaid tag: "v1.0"
```

## User journey

```mermaid
journey
  title Onboarding flow
  section Setup
    Clone repo: 5: Developer
    Install tools: 4: Developer
  section Verify
    Run tests: 5: Developer, CI
```

## ZenUML (`v13`)

Method calls must use valid call syntax (`A->B.method() { ... }`), not HTTP paths with slashes.

```mermaid
zenuml
  @Actor Client
  @Boundary API
  @Database DB
  Client->API.getStatus() {
    API->DB.query()
    return ok
  }
```

## Requirement diagram

```mermaid
requirementDiagram
  requirement req_syntax {
    id: 1
    text: Diagrams must pass v13 parse checks.
    risk: low
    verifymethod: test
  }
  element ci_check {
    type: workflow
  }
  ci_check - verifies -> req_syntax
```
