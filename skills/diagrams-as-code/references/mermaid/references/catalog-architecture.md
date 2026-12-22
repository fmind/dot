# Architecture, Planning & Agent Diagrams

Verified starter snippets for infrastructure, C4, agent workflows, roadmaps, and tree views. Every `mermaid` block below passes Mermaid v13 validation with zero warnings.

## Compatibility

| Diagram                   | GitHub / Zensical (v12) | v13 CLI (`svg` / `ascii`) |
| ------------------------- | ----------------------- | ------------------------- |
| `architecture`            | Use `architecture-beta` | Both accepted             |
| `C4Context`..`Deployment` | Yes                     | Yes                       |
| `c4-beta`                 | No (pre-render SVG)     | Yes                       |
| `block`                   | Use `block-beta`        | Both accepted             |
| `kanban`                  | Check target (v11.4+)   | Yes                       |
| `gantt`                   | Yes                     | Yes                       |
| `timeline`                | Yes                     | Yes                       |
| `mindmap`                 | Yes                     | Yes                       |
| `treeView`                | No (pre-render SVG)     | Yes                       |
| `usecase`                 | No (pre-render SVG)     | Yes                       |
| `agentflow`               | No (pre-render SVG)     | Yes                       |
| `eventmodeling`           | No (pre-render SVG)     | Yes                       |

## Architecture diagram

Use `architecture-beta` for wider GitHub/Zensical compatibility. Built-in icons include `cloud`, `database`, `disk`, `internet`, and `server`.

```mermaid
architecture-beta
  group api(cloud)[API Layer]
  service gateway(server)[Gateway] in api
  service db(database)[Postgres] in api
  service cache(disk)[Redis] in api
  gateway:R -- L:db
  gateway:B -- T:cache
```

## C4 model (`C4Context`, `C4Container`, `C4Component`, `C4Dynamic`, `C4Deployment`)

Use classic `C4*` macros for GitHub/Zensical compatibility. For interactive multi-container C4 explorers, use [LikeC4](../../likec4.md).

```mermaid
C4Context
  title System Context
  Person(dev, "Developer", "Edits docs and diagrams")
  System(repo, "Docs Site", "Zensical and GitHub Pages")
  Rel(dev, repo, "Pushes Markdown")
```

```mermaid
C4Container
  title Container view
  Person(dev, "Developer")
  Container(web, "Docs", "Zensical")
  Rel(dev, web, "Reads")
```

```mermaid
C4Deployment
  title Deployment
  Deployment_Node(gh, "GitHub", "Pages") {
    Container(site, "Static Site", "HTML")
  }
```

## C4 beta DSL (`v13`)

Valid element kinds: `person`, `softwareSystem`, `container`, `component`, `group`, `deploymentNode`, `infrastructureNode`. Relations require `--> : "Label"`.

```mermaid
c4-beta
  person dev "Developer"
  softwareSystem app "Service"
  dev --> app : "Uses"
```

## Block diagram

Use `block-beta` for wider compatibility across v11/v12 renderers.

```mermaid
block-beta
  columns 3
  In["Input"] space Out["Output"]
  In --> Process["Worker"]
  Process --> Out
```

## Kanban board

```mermaid
kanban
  Todo
    t1[Draft architecture]
  Doing
    t2[Verify syntax]
  Done
    t3[Enable CI check]
```

## Gantt chart

```mermaid
gantt
  title Release plan
  dateFormat YYYY-MM-DD
  section Build
    Draft docs :a1, 2026-01-01, 3d
    Verify diagrams :after a1, 2d
```

## Timeline

```mermaid
timeline
  title Mermaid evolution
  2024 : v11 architecture and kanban
  2025 : radar, treemap, packet
  2026 : v13 DOM-free core and CLI
```

## Mindmap

```mermaid
mindmap
  root((Diagrams))
    Docs
      Mermaid
      Typst
    Architecture
      Typst
      LikeC4
```

## Tree view (`v13`)

```mermaid
treeView
  docs/
    index.md
    architecture.md
  zensical.toml
```

## Use case (`v13`)

```mermaid
usecase
  direction LR
  actor Dev("Developer")
  systemBoundary "Repo CI"
    Lint("Validate Mermaid")
    Build("Build site")
  end
  Dev --> Lint
  Dev --> Build
```

## Agentflow (`v13`)

Visualizes LLM/agent steps, tools, and decisions.

```mermaid
agentflow TB
  flow reviewer["Review Agent"]
    input["Read diff"]@{ shape: input }
    check["Run linter"]@{ shape: tool }
    ok["Pass?"]@{ shape: decision }
    input --> check --> ok
  end
```

## Event modeling (`v13`)

Use unquoted identifier names (`tf 01 ui CreateOrderUI`, not quoted strings).

```mermaid
eventmodeling
  tf 01 ui CreateOrderUI
  tf 02 cmd CreateOrder
  tf 03 evt OrderCreated
  tf 04 rmo OrderSummary
```
