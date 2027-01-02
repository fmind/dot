# Architecture

System I/O boundaries and strict one-way package layers for dot.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     2 |           2 |    0 |       0 |      0 |

## Overview

| Status | ID | Title | Source |
| --- | --- | --- | --- |
| [implemented] | [ARCH-BOUNDARIES](#arch-boundaries-cli-git-config-and-harness-boundaries-enforce-contracts) | CLI, Git, config, and harness boundaries enforce contracts | [`tests/claims/claim_architecture_test.go`](../tests/claims/claim_architecture_test.go) (`TestArchSystemBoundaries`) |
| [implemented] | [ARCH-LAYERS](#arch-layers-packages-follow-a-strict-one-way-layer-dag) | Packages follow a strict one-way layer DAG | [`tests/claims/claim_architecture_test.go`](../tests/claims/claim_architecture_test.go) (`TestArchPackageLayers`) |

## ARCH-BOUNDARIES: CLI, Git, config, and harness boundaries enforce contracts

Every inbound, outbound, and storage boundary of `dot` is proved with live accept and reject rules inside isolated temporary homes and Git repositories.

Steps:

- [x] boundary: CLI
  - [x] discover: CLI
  - [x] accept: prints version cleanly
  - [x] reject: unknown command exits with usage code 2
- [x] boundary: Git
  - [x] accept: resolves top-level Git root for valid repository
  - [x] reject: rejects non-repository directory
- [x] boundary: Config Store
  - [x] accept: falls back to built-in defaults when implicit config is absent
  - [x] reject: fails closed when explicit config path is missing
- [x] boundary: Harness Stores
  - [x] accept: lists installed harness trust stores without mutating files

Metadata:

- Status: [implemented]
- Source: [`tests/claims/claim_architecture_test.go`](../tests/claims/claim_architecture_test.go) (`TestArchSystemBoundaries`)
- Tags: `architecture` `cli` `storage`
- Diagrams: [System](diagrams/system.md)

## ARCH-LAYERS: Packages follow a strict one-way layer DAG

All production packages flow strictly downward from `cmd/dot` and `cmd/dot-ops` to `internal/errs` and `internal/fsx`, keeping entrypoints free of `internal/testkit` and foundational packages free of external dependencies.

Steps:

- [x] packages: Package Architecture

Metadata:

- Status: [implemented]
- Source: [`tests/claims/claim_architecture_test.go`](../tests/claims/claim_architecture_test.go) (`TestArchPackageLayers`)
- Tags: `architecture`
- Diagrams: [Packages](diagrams/packages.md)
