# Data, Specs & Framework Diagrams

Verified starter snippets for charts, protocol layouts, structured data, and strategy frameworks. Every `mermaid` block below passes Mermaid v13 validation with zero warnings.

For quantitative publication charts with baselines and CVD palettes, prefer [charts](../../charts.md).

## Compatibility

| Diagram         | GitHub / Zensical (v12) | v13 CLI (`svg` / `ascii`) |
| --------------- | ----------------------- | ------------------------- |
| `pie`           | Yes                     | Yes                       |
| `quadrantChart` | Yes                     | Yes                       |
| `xychart`       | Use `xychart-beta`      | Both accepted             |
| `sankey`        | Use `sankey-beta`       | Both accepted             |
| `treemap`       | Check target (v11.6+)   | Both (`treemap-beta`)     |
| `radar`         | Check target (v11.6+)   | Both (`radar-beta`)       |
| `packet`        | Check target (v11+)     | Both (`packet-beta`)      |
| `venn`          | No (pre-render SVG)     | Both (`venn-beta`)        |
| `wardley`       | No (pre-render SVG)     | Yes                       |
| `cynefin`       | No (pre-render SVG)     | Yes                       |
| `ishikawa`      | No (pre-render SVG)     | Both (`ishikawa-beta`)    |
| `railroad`      | No (pre-render SVG)     | Yes (4 syntax variants)   |
| `json` / `yaml` | No (pre-render SVG)     | Yes                       |
| `info`          | Yes (shows version)     | Yes                       |

## Pie chart

```mermaid
pie showData
  title Diagram usage
  "Flowchart" : 45
  "Sequence" : 30
  "Architecture" : 25
```

## Quadrant chart

```mermaid
quadrantChart
  title Tool choice
  x-axis Simple --> Expressive
  y-axis Static --> Interactive
  quadrant-1 Explorers
  quadrant-2 Prototypes
  quadrant-3 Inline docs
  quadrant-4 Standalone exports
  Mermaid: [0.35, 0.25]
  Typst: [0.7, 0.3]
  LikeC4: [0.85, 0.85]
```

## XY chart

```mermaid
xychart-beta
  title "Docs visits (k)"
  x-axis [Q1, Q2, Q3, Q4]
  y-axis "Visits" 0 --> 100
  bar [20, 45, 65, 90]
  line [15, 40, 60, 85]
```

## Sankey diagram

```mermaid
sankey-beta
Source,Parsed,100
Parsed,Valid,95
Parsed,Errors,5
```

## Treemap

```mermaid
treemap-beta
"Platform"
  "API": 40
  "Web": 35
  "Workers": 25
```

## Radar chart

```mermaid
radar-beta
  title "Renderer fit"
  axis speed["Speed"], portable["Portability"], layout["Layout"]
  curve m["Mermaid"]{5, 5, 3}
  curve t["Typst"]{4, 3, 5}
```

## Packet diagram

```mermaid
packet-beta
  0-15: "Source Port"
  16-31: "Dest Port"
  32-63: "Sequence Number"
```

## Venn diagram (`v13`)

```mermaid
venn-beta
  set A["GitHub"]
  set B["Zensical"]
  union A,B["Portable"]
```

## Wardley map (`v13`)

```mermaid
wardley
  title Docs pipeline
  anchor Reader [0.95, 0.70]
  component "README" [0.75, 0.80]
  component "Mermaid CLI" [0.45, 0.55]
  Reader -> "README"
  "README" -> "Mermaid CLI"
```

## Cynefin framework (`v13`)

```mermaid
cynefin
  title Problem domains
  clear "Lint rules"
  complicated "Layout tuning"
  complex "System evolution"
  chaotic "Live outage"
  confusion "Untriaged bug"
```

## Ishikawa / fishbone (`v13`)

```mermaid
ishikawa-beta
  "Broken diagram"
    Syntax
      "Unescaped hash"
      "Wrong header"
    Tooling
      "No CI check"
      "Version drift"
```

## Railroad grammar diagrams (`v13`)

Supports `railroad` (functional DSL), `railroad-ebnf`, `railroad-abnf`, and `railroad-peg` (every rule ends with `;`).

```mermaid
railroad-ebnf
  diagram = header , body ;
  header = "flowchart" | "sequenceDiagram" ;
```

```mermaid
railroad
  diagram = sequence(nonterminal("header"), nonterminal("body")) ;
  header = choice(terminal("flowchart"), terminal("sequenceDiagram")) ;
```

```mermaid
railroad-abnf
  diagram = header SP body ;
  header = "flowchart" / "sequenceDiagram" ;
```

```mermaid
railroad-peg
  diagram <- header body ;
  header <- "flowchart" / "sequenceDiagram" ;
```

## JSON & YAML diagrams (`v13`)

```mermaid
json
  {
    "theme": "base",
    "layout": "dagre"
  }
```

```mermaid
yaml
  theme: base
  layout: dagre
```

## Info diagram

Shows the active Mermaid build/version in GitHub or Zensical.

```mermaid
info
```
