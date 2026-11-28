# OpenSpec Authoring Guide

Reusable spec, proposal, and mini-ADR patterns for applying OpenSpec across CLIs, services, agent tools, and infra repositories. Keep specs readable for a 30-second human pre-implementation review while passing `openspec validate --all --strict --no-interactive`.

## 1. Choose granular single-noun capabilities

Split `openspec/specs/<capability>/spec.md` along clear domain seams: never bundle unrelated areas with `-and-`, and never split down to per-subcommand micro-files.

| Project archetype       | Example capability slugs                                          | Best `## Examples` visual                                           |
| ----------------------- | ----------------------------------------------------------------- | ------------------------------------------------------------------- |
| **CLI / local engine**  | `cli`, `config`, `storage`, `schemas`, `index`, `events`, `watch` | CLI commands + JSON/text output, YAML/JSONL snippets, lookup tables |
| **Infra / DNS / IaC**   | `network`, `dns`, `database`, `iam`, `state`, `ci`                | 3–5 box inline `mermaid` topology/flow + ports/roles/quotas table   |
| **Service / Web / API** | `api`, `auth`, `billing`, `jobs`, `webhooks`, `ui`                | Request/response payloads or `sequenceDiagram` + status-code table  |
| **Agents / Evals**      | `tools`, `memory`, `routing`, `guardrails`, `evals`               | Prompt/tool contract snippet or 3–5 box flow + budget/latency table |

Guardrails:

- **Stay behavioral**: describe observable contracts (exit codes, permissions, schemas, latency/size bounds), never internal filenames, classes, or constants.
- **No duplication**: link to published JSON Schemas, OpenAPI specs, or CLI reference pages instead of copying field lists.
- **Skip OpenSpec on trivial repos**: standalone doc sites, single-file scripts, and tiny libraries do not need `openspec/`.

## 2. Main spec anatomy (`openspec/specs/<cap>/spec.md`)

Lead for human review first, keeping every `### Requirement:` body strictly under `500` characters (`openspec validate --strict` warns above `500` chars):

```markdown
# Capability

## Purpose

Two plain sentences stating what this capability provides, for whom, and how it fits the system.

## Non-goals

- Explicit boundary 1 that prevents scope creep.
- Explicit boundary 2.

## Examples

Concrete happy-path CLI/config snippet, or a 3–5 box inline `mermaid` diagram for spatial/infra flows (per `diagrams-as-code`). Put lookup tables (exit codes, limits, precedence, ports, IAM roles) here, not inside `### Requirement:`.

## Requirements

### Requirement: Single Clear Behavior

One-sentence `MUST`/`SHALL` guarantee.

- **Problem**: concrete risk or pain this rule prevents.
- **Solution**: plain-language behavior or mechanism.
- **Limit** / **Limits**: optional numeric bounds or thresholds (omit when none).
- **Failure**: optional fail-closed or fallback contract (omit when obvious).

#### Scenario: Terse boundary or failure case

- **WHEN** <literal command, config, or trigger>
- **THEN** <literal exit code, output, or state effect>
```

## 3. Proposals (`openspec/changes/<id>/proposal.md`)

Make `proposal.md` a sub-1-page, 30-second UX approval gate before writing deltas or code:

- **Problem**: concrete user or system pain.
- **Before / After**: exact new CLI flag, output, config block, or tiny flow showing the UX change.
- **Touched capabilities**: list each `openspec/specs/<cap>` modified or added.
- **First slice & Out of Scope**: smallest testable vertical slice plus explicit deferrals.

## 4. Mini-ADR (`design.md`) vs durable ADR (`docs/decisions/`)

Use a two-tier rule so routine decisions stay lightweight while foundational ones stay browsable after archival:

| Decision scope                                                                                                                | Where to document options & rationale                                                                                                                                                                                              |
| ----------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Feature-local or reversible** (CLI flag shape, local data layout, retry policy)                                             | **Mini-ADR inside `openspec/changes/<id>/design.md`**: list `2`–`3` options (including a simpler baseline / do nothing), state the chosen option and why, plus failure modes and rollback. Archives automatically with the change. |
| **Cross-cutting or hard to reverse** (storage engine, cloud/network topology, security/tenancy model, breaking format change) | **1-page ADR in `docs/decisions/NNNN-<slug>.md`** (per [adr-rfc](../../docs/references/adr-rfc.md)), linked from `design.md` so it stays visible after `openspec archive`.                                                         |

## 5. Archive sync checklist

`openspec archive -y <change-id>` merges only `## Requirements` deltas and leaves `## Examples` untouched. Before finishing an archive:

1. Replace any new capability's `TBD` `## Purpose` (`>= 50` chars).
1. Sync `## Examples` and lookup tables in touched main specs whenever a delta changed flags, config keys, diagrams, or limits.
1. Run `dprint fmt` and pass both `openspec validate --all --strict --no-interactive` and `openspec validate --archived --strict --no-interactive`.
