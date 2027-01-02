# CLI

Shared exit-code, JSON error envelope, and configuration loading contracts.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     2 |           2 |    0 |       0 |      0 |

## Overview

| Status | ID | Title | Source |
| --- | --- | --- | --- |
| [implemented] | [CLI-CONFIG](#cli-config-config-loads-defaults-and-validates-dotyaml-strictly) | Config loads defaults and validates dot.yaml strictly | [`tests/claims/claim_cli_test.go`](../tests/claims/claim_cli_test.go) (`TestCLIConfigLoading`) |
| [implemented] | [CLI-CONTRACTS](#cli-contracts-cli-enforces-exit-codes-and-json-error-envelopes) | CLI enforces exit codes and JSON error envelopes | [`tests/claims/claim_cli_test.go`](../tests/claims/claim_cli_test.go) (`TestCLIContracts`) |

## Dependencies

```mermaid
flowchart LR
  accTitle: CLI Dependencies
  accDescr: Local claim dependencies and direct external prerequisites.
  CLI_CONFIG["CLI-CONFIG"]
  CLI_CONTRACTS["CLI-CONTRACTS"]
  subgraph ext_architecture["Architecture"]
    ARCH_BOUNDARIES(["ARCH-BOUNDARIES"])
  end
  CLI_CONFIG --> CLI_CONTRACTS
  CLI_CONTRACTS -.-> ARCH_BOUNDARIES
```

## CLI-CONFIG: Config loads defaults and validates dot.yaml strictly

`dot config` falls back to built-in defaults when `~/.config/dot.yaml` is absent, reads valid YAML files, and rejects unknown keys, YAML aliases, and invalid schema entries without echoing rejected values.

Steps:

- [x] accept: reports built-in defaults when config file is absent
- [x] accept: loads explicit valid dot.yaml file
- [x] reject: rejects unknown fields, YAML aliases, and invalid domains without echoing values

Metadata:

- Status: [implemented]
- Source: [`tests/claims/claim_cli_test.go`](../tests/claims/claim_cli_test.go) (`TestCLIConfigLoading`)
- Requires: [CLI-CONTRACTS](#cli-contracts-cli-enforces-exit-codes-and-json-error-envelopes)
- Tags: `cli` `config` `security`

## CLI-CONTRACTS: CLI enforces exit codes and JSON error envelopes

Invalid flags, extra arguments, and unknown commands exit 2 with empty stdout, emit structured JSON error envelopes when `--json` is active, honor `--json=false` overrides, and avoid treating flag values resembling `-j` as JSON mode.

Steps:

- [x] reject: usage errors exit 2 with structured JSON error envelopes
- [x] reject: operational errors exit 1 with coded JSON error envelopes
- [x] accept: later --json=false reverts errors to plain text
- [x] accept: flag value resembling -j does not enable JSON mode

Metadata:

- Status: [implemented]
- Source: [`tests/claims/claim_cli_test.go`](../tests/claims/claim_cli_test.go) (`TestCLIContracts`)
- Requires: [ARCH-BOUNDARIES](architecture.md#arch-boundaries-cli-git-config-and-harness-boundaries-enforce-contracts)
- Tags: `cli`
