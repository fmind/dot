# OpenSpec Authoring Guide

Keep every OpenSpec file scannable in 30 seconds by a busy reviewer while passing `openspec validate --all --strict --no-interactive`.

## Readability Rules

- **One job per file**: `proposal.md` owns why/UX, `specs/` owns contracts, `design.md` owns trade-offs, and `tasks.md` owns the checklist.
- **Zero prose pseudocode**: never translate code, helper signatures, or test matrices into prose; review code in `git diff`.
- **Short lines and tables**: keep bullets `<= 20` words, `WHEN`/`THEN` and tasks `<= 15` words, and put `4+` items in tables.

## 1. Granular Single-Noun Capabilities

Split `openspec/specs/<capability>/spec.md` along domain seams: no `-and-` bundles, no per-subcommand micro-files, and no internal code symbols. Link to JSON Schemas, OpenAPI specs, or CLI references instead of copying fields.

| Archetype     | Example capability slugs                            | Best `## Examples` visual                         |
| ------------- | --------------------------------------------------- | ------------------------------------------------- |
| **CLI**       | `cli`, `config`, `storage`, `schemas`, `events`     | CLI + output snippets, YAML/JSONL, lookup tables  |
| **Infra/IaC** | `network`, `dns`, `database`, `iam`, `state`, `ci`  | 3–5 box `mermaid` flow + ports/roles/quotas table |
| **Service**   | `api`, `auth`, `billing`, `jobs`, `webhooks`, `ui`  | Payloads or `sequenceDiagram` + status-code table |
| **Agents**    | `tools`, `memory`, `routing`, `guardrails`, `evals` | Tool contract snippet or flow + budget table      |

## 2. Main Specs (`openspec/specs/<cap>/spec.md`)

Target `<= 400` chars per `### Requirement:` body (`openspec validate --strict` fails above `500`). Put lookup tables in `## Examples` and never echo the `MUST` line or table inside `- **Solution**:`:

```markdown
# Capability

## Purpose

Two plain sentences stating what this capability provides and how it fits the system.

## Non-goals

- Explicit boundary 1.
- Explicit boundary 2.

## Examples

Short happy-path snippet (or 3–5 box `mermaid` diagram) plus compact lookup tables.

## Requirements

### Requirement: Single Clear Behavior

One-sentence `MUST`/`SHALL` guarantee.

- **Problem**: concrete risk or pain this rule prevents.
- **Solution**: plain-language behavior referencing tables above when helpful.
- **Limit** / **Limits**: optional numeric bounds.
- **Failure**: optional fail-closed or fallback rule.

#### Scenario: Terse boundary or failure case

- **WHEN** <literal trigger in 8–15 words>
- **THEN** <literal exit code, output, or effect in 8–15 words>
```

## 3. Change Artifacts (`openspec/changes/<id>/`)

| File                  | Budget                       | Job & what to omit                                                                                |
| --------------------- | ---------------------------- | ------------------------------------------------------------------------------------------------- |
| `proposal.md`         | `<= 30` lines (`~180` words) | Why, short Before/After snippet, 2–4 bullets, Capabilities, Out of Scope. No code/tests.          |
| `specs/<cap>/spec.md` | Same as main spec            | Delta only (`ADDED`/`MODIFIED`/`REMOVED`), `WHEN`/`THEN` 8–15 words; no huge JSON dumps.          |
| `design.md`           | **Optional**, `<= 30` lines  | Omit when obvious. Otherwise Decisions table + brief Risks & Rollback. Zero prose pseudocode.     |
| `tasks.md`            | `<= 20` lines, `<= 15`w/item | Grouped `- [ ] X.Y <action> (<verify>)`, tests/docs in owning group. No repeated edge-case lists. |

### `proposal.md`

````markdown
# Proposal

## Why

Two plain sentences on the pain and why this change fixes it (`>= 50` chars).

## What Changes

```bash
# Short concrete Before / After CLI, config, or output snippet (3–6 lines)
```

- Single-idea change bullet 1.
- Single-idea change bullet 2.

## Capabilities

### Modified Capabilities

- `<cap>`: one-line summary of the contract change.

## Out of Scope

- Explicit deferral 1.
````

### `design.md` (only when trade-offs are non-obvious)

Omitting `design.md` intentionally leaves `design` in `missingPrerequisites` under `spec-driven` (`validate` and `archive` still pass). Keep local reversible choices in this table; promote cross-cutting or irreversible bets to `docs/decisions/NNNN-<slug>.md` (per [adr-rfc](../../docs/references/adr-rfc.md)) and link them here.

```markdown
# Design

See `proposal.md` for motivation and `specs/` for contracts.

## Decisions

| Decision       | Choice            | Alternatives rejected                   |
| -------------- | ----------------- | --------------------------------------- |
| Core interface | Chosen CLI or API | Simpler baseline and why it falls short |

## Risks & Rollback

- **Key risk**: short mitigation or doc note.
- **Rollback**: how to revert cleanly.
```

### `tasks.md`

```markdown
# Tasks

## 1. <Vertical Slice>

- [ ] 1.1 Implement <behavior> (unit and boundary tests).
- [ ] 1.2 Wire <CLI or endpoint> (integration test).

## 2. Docs & Verification

- [ ] 2.1 Update user docs and changelog.
- [ ] 2.2 Run `mise run format` and `mise run all`.
```

## 4. Archive Sync Checklist

`openspec archive -y <change-id>` merges only `## Requirements` deltas:

1. Replace any new capability's `TBD` `## Purpose` (`>= 50` chars).
1. Sync `## Examples` and tables in touched main specs when flags, config keys, diagrams, or limits changed.
1. Run `mise run format` and `mise run check:specs` (both `--all` and `--archived` with `--strict --no-interactive`).
