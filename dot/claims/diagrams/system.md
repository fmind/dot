# System

See [Claims](../README.md) and [CONTEXT.md](../CONTEXT.md).

## Boundaries

```mermaid
flowchart LR
  accTitle: System boundaries
  accDescr: Runtime-verified inbound actors, external services, and data stores grounded in passing claims.
  system["dot"]
  in_Developer_CI(["Developer / CI"])
  in_Developer_CI -->|"CLI"| system
  ext_Local_repositories["Local repositories"]
  system -.->|"Git (subprocess)"| ext_Local_repositories
  store_dot_yaml[("dot.yaml")]
  system -->|"Config Store (filesystem)"| store_dot_yaml
  store_agy_copilot_pi[("agy / copilot / pi")]
  system -->|"Harness Stores (filesystem)"| store_agy_copilot_pi
  style ext_Local_repositories fill:none,stroke-dasharray:5 3
```

| Kind | Name | Peer | Transport | Capabilities | Proven by |
| --- | --- | --- | --- | --- | --- |
| `inbound` | CLI | Developer / CI | `CLI` | `config`, `context`, `doctor`, `privacy`, `pull`, `status`, `trust` | [ARCH-BOUNDARIES](../architecture.md#arch-boundaries-cli-git-config-and-harness-boundaries-enforce-contracts) |
| `outbound` | Git | Local repositories | `subprocess` |  | [ARCH-BOUNDARIES](../architecture.md#arch-boundaries-cli-git-config-and-harness-boundaries-enforce-contracts) |
| `store` | Config Store | dot.yaml | `filesystem` |  | [ARCH-BOUNDARIES](../architecture.md#arch-boundaries-cli-git-config-and-harness-boundaries-enforce-contracts) |
| `store` | Harness Stores | agy / copilot / pi | `filesystem` |  | [ARCH-BOUNDARIES](../architecture.md#arch-boundaries-cli-git-config-and-harness-boundaries-enforce-contracts) |

### Verified Rules

| Boundary       | Kind     | Rule                                                           |
| -------------- | -------- | -------------------------------------------------------------- |
| CLI            | `accept` | prints version cleanly                                         |
| CLI            | `reject` | unknown command exits with usage code 2                        |
| Git            | `accept` | resolves top-level Git root for valid repository               |
| Git            | `reject` | rejects non-repository directory                               |
| Config Store   | `accept` | falls back to built-in defaults when implicit config is absent |
| Config Store   | `reject` | fails closed when explicit config path is missing              |
| Harness Stores | `accept` | lists installed harness trust stores without mutating files    |
