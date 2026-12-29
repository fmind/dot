---
name: terms-review
description: "Review ToS, GDPR/EU AI Act, SPDX licenses, and DPAs for intended use."
---

# Terms, Privacy & License Review

Assess whether an intended use fits its governing terms and regulations as a dated, non-legal decision.

Never treat silence as permission, and pick repo licenses with [project-license](../../github/references/project-license/GUIDE.md).

## Workflow

1. **Collect primary texts**: Record product, tier, entities, jurisdictions, scale, data flows, ToS, SPDX, DPAs, subprocessors, and model cards with effective dates.
2. **Resolve gaps**: Ignore marketing pages, resolve consumer/API/enterprise precedence, and mark missing texts `Unresolved`.
3. **Audit clauses**: Check commercial, API, scraping, export, sanctions, EU DSM Art. 4 TDM opt-out, and provenance against the checkpoints below.
4. **Deliver a dated verdict**: Run risk-gated review per [subagent](../../subagent/SKILL.md) on external findings ([proof ladder](../../engineering/references/testing.md#proof-ladder)).
5. **Output**: Return verdict (`Supported`, `Conditional`, `Not supported`, `Unresolved`) and table (`Requirement | Document & Clause | Finding | Status | Action`).
6. **Close clearly**: List ranked blockers, counsel and vendor questions, re-review triggers, and `Sources` with effective dates.

## Regulatory Checkpoints

- **GDPR**: Verify Art. 28 Controller vs Processor, Art. 6 and 9 basis, Art. 5 minimization across vector DBs, caches, and logs, and Arts. 12 to 22 erasure.
- **GDPR residency and incidents**: Confirm Art. 33 `<=72h` breach notice, Art. 35 DPIA, EU/EEA residency or SCCs plus TIA, and contractual ZDR on runtime endpoints.
- **EU AI Act ([2024/1689](https://eur-lex.europa.eu/eli/reg/2024/1689/oj/eng), amended by [2026/1744](https://eur-lex.europa.eu/eli/reg/2026/1744/oj))**: In force 27 Jul 2026, keeping prohibitions (Feb 2025), GPAI (Aug 2025), and Art. 50 (Aug 2026) active.
- **EU AI Act deferrals**: Regulation (EU) 2026/1744 deferred Annex III to **2 Dec 2027** and Annex I to **2 Aug 2028**.
- **EU AI Act triggers**: Check Art. 2 and 25 provider triggers, Art. 5 prohibitions (`Not supported`), and Art. 50 disclosure or watermarks.
- **High-Risk and GPAI**: Annex I/III deployers owe Art. 26 `>= 6-month` logs, Art. 27 FRIA, and Art. 73 reports. GPAI over `10^25` FLOPs triggers Art. 53/55 duties.

## SPDX Traps

| Tier                    | Examples                                                                                            | Key delta                                                         |
| ----------------------- | --------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------- |
| Permissive / Weak       | `MIT`, `Apache-2.0`, `BSD-2/3-Clause`, `MPL-2.0`, `LGPL-2.1/3.0`                                    | Keep notices (`Apache-2.0` `NOTICE`), check relinking/file edits  |
| Strong copyleft         | `GPL-2.0/3.0`, `AGPL-3.0`                                                                           | Source release on distribution or SaaS and transitive taint       |
| Source-available / data | `BSL-1.1`, `SSPL-1.0`, `Elastic-2.0`, Commons Clause, Llama/Gemma/Rail, `CC-BY/SA/NC-4.0`, `CDLA-2` | Non-OSI: check hosting, consulting, distillation, MAU, AUP, SA/NC |

- **Analysis only**: Accepting terms, buying, or contacting vendors requires approval, and client details stay private. Pair code audits with [code-review](code-review.md).
