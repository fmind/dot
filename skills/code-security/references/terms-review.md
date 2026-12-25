---
name: terms-review
description: "Review ToS, GDPR/EU AI Act, SPDX licenses, and DPAs for intended use."
---

# Terms, Privacy & License Review

Assess whether an intended use fits its governing terms and regulations as a dated, non-legal decision.

Never treat silence as permission, and pick repo licenses with [project-license](../../github/references/project-license/GUIDE.md).

## Workflow

### 1. Collect primary texts

- Record product, version, tier, entities, jurisdictions, scale, data flows, and regulations, ignoring marketing pages.
- Read signed agreements, ToS, SPDX licenses, DPAs, subprocessors, and model or dataset cards with effective dates.
- Resolve consumer, API, and enterprise precedence, marking missing texts `Unresolved`.

### 2. Audit clauses

- Check commercial, API, scraping, export, sanctions, EU DSM Art. 4 TDM opt-out, and provenance against the checklists below.

### 3. Deliver a dated verdict

- Run risk-gated review per [subagent](../../subagent/SKILL.md) on external or commercial findings ([proof ladder](../../engineering/references/testing.md#proof-ladder)).
- Return a dated verdict (`Supported`, `Conditional`, `Not supported`, `Unresolved`) and table (`Requirement | Document & Clause | Finding | Status | Action`).
- List ranked blockers, counsel and vendor questions, re-review triggers, and closing `Sources` with effective dates.

## GDPR, DPIA, and Residency

- **Role and DPA**: Confirm Controller vs Processor (Art. 28), Art. 6 and 9 basis, Arts. 13 to 14 notices, signed DPA, and subprocessor notice.
- **Residency and ZDR**: Verify EU/EEA storage, inference, and logs, adequacy or SCCs plus TIA, and contractual ZDR matching runtime endpoints.
- **Retention and rights**: Check Art. 5 minimization across vector DBs, caches, and logs, Arts. 12 to 22 erasure, Art. 35 DPIA, and `<=72h` breach notice (Art. 33).

## EU AI Act (2024/1689, amended by 2026/1744)

Regulation (EU) 2026/1744 (in force 27 Jul 2026) kept prohibitions (Feb 2025), GPAI (Aug 2025), and Art. 50 (Aug 2026) active while deferring Annex III to **2 Dec 2027** and Annex I to **2 Aug 2028**.

- **Scope (Art. 2, 25)**: Check non-EU territorial scope and provider triggers for rebranding, substantial modification, or high-risk repurposing.
- **Prohibited (Art. 5, `Not supported`)**: Manipulation, social scoring, profiling policing, facial scraping, workplace or school emotion inference, and live public biometric ID.
- **High-Risk (Annex I and III)**: Covers safety, biometrics, critical infra, education, HR, credit, law enforcement, migration, and justice.
- **High-Risk duties**: Providers owe conformity, QMS, data governance, and logs. Deployers owe Art. 26 oversight, `>= 6-month` logs, worker notice, Art. 27 FRIA, and Art. 73 reports.
- **Limited (Art. 50) and GPAI (Art. 53/55)**: Chatbots and synthetic media need disclosure and watermarks. GPAI over `10^25` FLOPs needs systemic-risk, TDM, and summary compliance.

## SPDX Matrix

| Tier                    | Examples                                                                                            | Key obligations                                                                  |
| ----------------------- | --------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------- |
| Permissive              | `MIT`, `Apache-2.0`, `BSD-2/3-Clause`                                                               | Keep notices (`Apache-2.0` adds patent grant and `NOTICE`)                       |
| Weak copyleft           | `MPL-2.0`, `LGPL-2.1/3.0`                                                                           | Disclose file or library edits and check relinking                               |
| Strong copyleft         | `GPL-2.0/3.0`, `AGPL-3.0`                                                                           | Source release on distribution or SaaS and check transitive taint                |
| Source-available / data | `BSL-1.1`, `SSPL-1.0`, `Elastic-2.0`, Commons Clause, Llama/Gemma/Rail, `CC-BY/SA/NC-4.0`, `CDLA-2` | Non-OSI, check hosting, consulting, distillation, MAU, AUP, `SA`, and `NC` terms |

## Boundaries

- **Analysis only**: Accepting terms, buying, or contacting vendors requires approval, and client details stay out of public searches.

## Documentation

- [SPDX](https://spdx.org/licenses/)
- [GDPR (2016/679)](https://eur-lex.europa.eu/eli/reg/2016/679/oj/eng)
- [EU AI Act (2024/1689)](https://eur-lex.europa.eu/eli/reg/2024/1689/oj/eng)
- [Digital Omnibus on AI (2026/1744)](https://eur-lex.europa.eu/eli/reg/2026/1744/oj)
- [code-review](code-review/GUIDE.md)
