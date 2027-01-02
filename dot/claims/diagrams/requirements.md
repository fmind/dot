# Requirements

See [Claims](../README.md) and [CONTEXT.md](../CONTEXT.md).

## Claim Requirements

Metadata:

- Modules: 7
- Claims: 10
- Dependencies: 9

```mermaid
flowchart LR
  accTitle: Claim Requirements
  accDescr: Cross-module requirement dependencies aggregated by module.
  architecture["Architecture"]
  budgets["Context Budgets"]
  cli["CLI"]
  doctor["Doctor"]
  privacy["Privacy"]
  repositories["Repositories"]
  trust["Trust"]
  budgets -->|"1"| cli
  cli -->|"1"| architecture
  doctor -->|"1"| budgets
  doctor -->|"1"| trust
  privacy -->|"1"| cli
  repositories -->|"1"| architecture
  trust -->|"1"| cli
```

| Status | Claim | Module | Title | Requires | Required by |
| --- | --- | --- | --- | --- | --- |
| [implemented] | [ARCH-BOUNDARIES](../architecture.md#arch-boundaries-cli-git-config-and-harness-boundaries-enforce-contracts) | [Architecture](../architecture.md) | CLI, Git, config, and harness boundaries enforce contracts |  | [CLI-CONTRACTS](../cli.md#cli-contracts-cli-enforces-exit-codes-and-json-error-envelopes), [REPO-STATUS](../repositories.md#repo-status-status-reports-git-state-and-rejects-non-repositories) |
| [implemented] | [ARCH-LAYERS](../architecture.md#arch-layers-packages-follow-a-strict-one-way-layer-dag) | [Architecture](../architecture.md) | Packages follow a strict one-way layer DAG |  |  |
| [implemented] | [CTX-BUDGET](../budgets.md#ctx-budget-context-command-checks-budgets-duplicates-and-conflicting-flags) | [Context Budgets](../budgets.md) | Context command checks budgets, duplicates, and conflicting flags | [CLI-CONTRACTS](../cli.md#cli-contracts-cli-enforces-exit-codes-and-json-error-envelopes) | [DOC-HYGIENE](../doctor.md#doc-hygiene-doctor-emits-grouped-read-only-checks-and-honors-quiet-filtering) |
| [implemented] | [CLI-CONFIG](../cli.md#cli-config-config-loads-defaults-and-validates-dotyaml-strictly) | [CLI](../cli.md) | Config loads defaults and validates dot.yaml strictly | [CLI-CONTRACTS](../cli.md#cli-contracts-cli-enforces-exit-codes-and-json-error-envelopes) | [PRIV-SCAN](../privacy.md#priv-scan-privacy-scan-flags-denied-tokens-and-staged-leaks), [TRUST-LIFECYCLE](../trust.md#trust-lifecycle-trust-previews-applies-lists-refuses-home-and-prunes-stale-entries) |
| [implemented] | [CLI-CONTRACTS](../cli.md#cli-contracts-cli-enforces-exit-codes-and-json-error-envelopes) | [CLI](../cli.md) | CLI enforces exit codes and JSON error envelopes | [ARCH-BOUNDARIES](../architecture.md#arch-boundaries-cli-git-config-and-harness-boundaries-enforce-contracts) | [CLI-CONFIG](../cli.md#cli-config-config-loads-defaults-and-validates-dotyaml-strictly), [CTX-BUDGET](../budgets.md#ctx-budget-context-command-checks-budgets-duplicates-and-conflicting-flags) |
| [implemented] | [DOC-HYGIENE](../doctor.md#doc-hygiene-doctor-emits-grouped-read-only-checks-and-honors-quiet-filtering) | [Doctor](../doctor.md) | Doctor emits grouped read-only checks and honors quiet filtering | [CTX-BUDGET](../budgets.md#ctx-budget-context-command-checks-budgets-duplicates-and-conflicting-flags), [TRUST-LIFECYCLE](../trust.md#trust-lifecycle-trust-previews-applies-lists-refuses-home-and-prunes-stale-entries) |  |
| [implemented] | [PRIV-SCAN](../privacy.md#priv-scan-privacy-scan-flags-denied-tokens-and-staged-leaks) | [Privacy](../privacy.md) | Privacy scan flags denied tokens and staged leaks | [CLI-CONFIG](../cli.md#cli-config-config-loads-defaults-and-validates-dotyaml-strictly) |  |
| [implemented] | [REPO-PULL](../repositories.md#repo-pull-pull-fast-forwards-safely-and-refuses-dirty-or-diverged-trees) | [Repositories](../repositories.md) | Pull fast-forwards safely and refuses dirty or diverged trees | [REPO-STATUS](../repositories.md#repo-status-status-reports-git-state-and-rejects-non-repositories) |  |
| [implemented] | [REPO-STATUS](../repositories.md#repo-status-status-reports-git-state-and-rejects-non-repositories) | [Repositories](../repositories.md) | Status reports Git state and rejects non-repositories | [ARCH-BOUNDARIES](../architecture.md#arch-boundaries-cli-git-config-and-harness-boundaries-enforce-contracts) | [REPO-PULL](../repositories.md#repo-pull-pull-fast-forwards-safely-and-refuses-dirty-or-diverged-trees) |
| [implemented] | [TRUST-LIFECYCLE](../trust.md#trust-lifecycle-trust-previews-applies-lists-refuses-home-and-prunes-stale-entries) | [Trust](../trust.md) | Trust previews, applies, lists, refuses HOME, and prunes stale entries | [CLI-CONFIG](../cli.md#cli-config-config-loads-defaults-and-validates-dotyaml-strictly) | [DOC-HYGIENE](../doctor.md#doc-hygiene-doctor-emits-grouped-read-only-checks-and-honors-quiet-filtering) |
