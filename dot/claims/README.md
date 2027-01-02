# Claims

`dot` manages workstation configuration, repository sync, folder trust, privacy scans, and agent context budgets through one deterministic Go CLI.

See [CONTEXT.md](CONTEXT.md) for background context and agreed assumptions.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|    10 |          10 |    0 |       0 |      0 |

## Modules

| Module                          | Summary                                                                                                 | Total | Implemented | Todo | Skipped | Broken |
| ------------------------------- | ------------------------------------------------------------------------------------------------------- | ----: | ----------: | ---: | ------: | -----: |
| [Architecture](architecture.md) | System I/O boundaries and strict one-way package layers for dot.                                        |     2 |           2 |    0 |       0 |      0 |
| [Context Budgets](budgets.md)   | Context budget measurement and duplicate discovery checks for instructions, skills, and subagents.      |     1 |           1 |    0 |       0 |      0 |
| [CLI](cli.md)                   | Shared exit-code, JSON error envelope, and configuration loading contracts.                             |     2 |           2 |    0 |       0 |      0 |
| [Doctor](doctor.md)             | Read-only workstation health checks across sync, Git signing, agents, context, and trust.               |     1 |           1 |    0 |       0 |      0 |
| [Privacy](privacy.md)           | Working-tree and staged Git privacy scanning against configured tokens and unapproved emails.           |     1 |           1 |    0 |       0 |      0 |
| [Repositories](repositories.md) | Read-only status inspection and safe fast-forward-only repository pulling.                              |     2 |           2 |    0 |       0 |      0 |
| [Trust](trust.md)               | Additive folder trust, listing, forbidden-path refusal, and stale-entry pruning across agent harnesses. |     1 |           1 |    0 |       0 |      0 |

## Diagrams

Visual diagrams compiled from verified claims and requirement links.

| Group                                    | Kinds          | Summary                                               | Claims |
| ---------------------------------------- | -------------- | ----------------------------------------------------- | -----: |
| [Packages](diagrams/packages.md)         | `packages`     | 15 packages, 54 imports, 14 external deps, 5 policies |      1 |
| [Requirements](diagrams/requirements.md) | `requirements` | 10 claims, 7 modules, 9 dependencies                  |     10 |
| [System](diagrams/system.md)             | `boundaries`   | 4 boundaries                                          |      1 |

## Tags

| Tag            | Total | Implemented | Todo | Skipped | Broken |
| -------------- | ----: | ----------: | ---: | ------: | -----: |
| `architecture` |     2 |           2 |    0 |       0 |      0 |
| `cli`          |     9 |           9 |    0 |       0 |      0 |
| `config`       |     1 |           1 |    0 |       0 |      0 |
| `context`      |     1 |           1 |    0 |       0 |      0 |
| `doctor`       |     1 |           1 |    0 |       0 |      0 |
| `git`          |     2 |           2 |    0 |       0 |      0 |
| `privacy`      |     1 |           1 |    0 |       0 |      0 |
| `security`     |     3 |           3 |    0 |       0 |      0 |
| `storage`      |     2 |           2 |    0 |       0 |      0 |
