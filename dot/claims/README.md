# Claims

See [CONTEXT.md](CONTEXT.md) for background context and agreed assumptions.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|    12 |          12 |    0 |       0 |      0 |

## Modules

| Module                                                 | Summary                                                                                                                      | Total | Implemented | Todo | Skipped | Broken |
| ------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------- | ----: | ----------: | ---: | ------: | -----: |
| [CLI & Configuration Contracts](cli-contracts.md)      | Top-level CLI entry behavior, completion protocol, and configuration precedence boundaries.                                  |     2 |           2 |    0 |       0 |      0 |
| [Agent Context Budget](context-budget.md)              | Black-box verification of `dot context` discovery measurements, `--source` inspection, budget checks, and duplicate guards.  |     2 |           2 |    0 |       0 |      0 |
| [Workstation Privacy Guard](privacy.md)                | Black-box verification of `dot privacy` working-tree, staged-index, commit-history, and fail-closed checks.                  |     2 |           2 |    0 |       0 |      0 |
| [Repository Operations & Harness Trust](repository.md) | Black-box verification of `dot status`, `dot pull`, and `dot trust` against real local Git repositories and harness configs. |     2 |           2 |    0 |       0 |      0 |
| [Declarative Config & Skill Sync](sync.md)             | Black-box verification of `dot sync` JSON/JSONC merging, managed shell blocks, skill links, and fail-closed checks.          |     2 |           2 |    0 |       0 |      0 |
| [Scoped Secret Injection](with-secret.md)              | Black-box verification of `with-secret` environment injection, presence checks, and fail-closed guards.                      |     2 |           2 |    0 |       0 |      0 |

## Tags

| Tag          | Total | Implemented | Todo | Skipped | Broken |
| ------------ | ----: | ----------: | ---: | ------: | -----: |
| `cli`        |    12 |          12 |    0 |       0 |      0 |
| `config`     |     1 |           1 |    0 |       0 |      0 |
| `context`    |     2 |           2 |    0 |       0 |      0 |
| `contracts`  |     1 |           1 |    0 |       0 |      0 |
| `privacy`    |     2 |           2 |    0 |       0 |      0 |
| `repository` |     1 |           1 |    0 |       0 |      0 |
| `secrets`    |     2 |           2 |    0 |       0 |      0 |
| `security`   |     7 |           7 |    0 |       0 |      0 |
| `sync`       |     2 |           2 |    0 |       0 |      0 |
| `trust`      |     1 |           1 |    0 |       0 |      0 |
