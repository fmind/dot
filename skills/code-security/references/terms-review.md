---
name: terms-review
description: "Review ToS, GDPR/EU AI Act, SPDX licenses, and DPAs for intended use."
---

# Terms, Privacy & License Review

Assess whether an intended use of a product, model, dataset, or library fits its governing terms and regulatory constraints as a dated, non-legal decision.

Never treat silence as permission, and use [project-license](../../github/references/project-license/GUIDE.md) when choosing a repository license.

## Workflow

### 1. Define context and collect primary texts

- Record product, version, tier, entities, jurisdictions, scale, data flows, and regulatory requirements while ignoring marketing pages.
- Inspect signed agreements, ToS, SPDX licenses, DPAs, subprocessors, and model or dataset cards with effective dates.
- Resolve consumer, API, and enterprise precedence, marking missing primary texts `Unresolved`.

### 2. Audit clauses against checklists

- Check commercial, API, scraping, export, sanctions, EU DSM Art. 4 TDM opt-out, and upstream provenance alongside the checklists below.

### 3. Verify and deliver a dated verdict

- Apply risk-gated review per [subagent](../../subagent/SKILL.md) on external or commercial findings.
- Report a dated verdict (`Supported`, `Conditional`, `Not supported`, `Unresolved`) and a clause table (`Requirement | Document & Clause | Finding | Status | Action`).
- Include ranked blockers, counsel and vendor questions, re-review triggers, and closing `Sources` with effective dates.

## GDPR, DPIA, and data residency checklist

- **Role and DPA**: Confirm Controller vs Processor (Art. 28), Art. 6 and 9 basis, Arts. 13 to 14 notices, signed tier-specific DPA, and subprocessor change notice.
- **Residency and ZDR**: Verify EU/EEA storage, inference, and logging residency, adequacy or SCCs plus TIA, and contractual ZDR and no-training matching runtime endpoints.
- **Retention and rights**: Check Art. 5 minimization across vector DBs, caches, and logs, Arts. 12 to 22 erasure, Art. 35 DPIA triggers, and `<=72h` breach SLA (Art. 33).

## EU AI Act (2024/1689, amended by 2026/1744)

Regulation (EU) 2026/1744 (in force 27 Jul 2026) kept prohibitions (Feb 2025), GPAI (Aug 2025), and Art. 50 transparency (Aug 2026) active while deferring Annex III to **2 Dec 2027** and Annex I to **2 Aug 2028**.

- **Scope and triggers**: Check Art. 2 non-EU territorial scope and Art. 25 provider triggers for rebranding, substantial modification, or high-risk repurposing.
- **Prohibited (Art. 5, `Not supported`)**: Manipulation, vulnerability exploitation, social scoring, profiling policing, facial scraping, workplace or school emotion inference, sensitive biometric categorization, and live public remote biometric ID.
- **High-Risk (Annex I and III)**: Covers safety components, biometrics, critical infra, education, HR, credit, law enforcement, migration, and justice.
- **High-Risk obligations**: Providers owe conformity, QMS, data governance, and logs, while deployers owe Art. 26 oversight, >= 6-month logs, worker notice, Art. 27 FRIA, and Art. 73 incident reporting.
- **Limited (Art. 50) and GPAI (Art. 53/55)**: Chatbots and synthetic media require disclosure and watermarking, while GPAI over 10^25 FLOPs requires systemic-risk, TDM, and training-summary compliance.

## SPDX code, weight, and dataset matrix

| Tier                    | Examples                                                                                                         | Key obligations                                                                            |
| ----------------------- | ---------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------ |
| Permissive              | `MIT`, `Apache-2.0`, `BSD-2/3-Clause`                                                                            | Keep notices (`Apache-2.0` adds patent grant and `NOTICE`)                                 |
| Weak copyleft           | `MPL-2.0`, `LGPL-2.1/3.0`                                                                                        | Disclose file or library edits and check relinking                                         |
| Strong copyleft         | `GPL-2.0/3.0`, `AGPL-3.0`                                                                                        | Trigger derivative or SaaS source release and check transitive taint                       |
| Source-available / data | `BSL-1.1`, `SSPL-1.0`, `Elastic-2.0`, Commons Clause, Llama/Gemma/Rail, `CC-BY/SA/NC-4.0`, `CDLA-Permissive-2.0` | Non-OSI, check hosting, consulting, redistribution, distillation, MAU, AUP, `SA`, and `NC` |

## Boundaries

- **Analysis only and privacy**: Accepting terms, buying, or contacting vendors requires approval, and client details stay out of public searches and shared fixtures.

## Documentation

- [SPDX](https://spdx.org/licenses/)
- [OSI](https://opensource.org/licenses)
- [GDPR (2016/679)](https://eur-lex.europa.eu/eli/reg/2016/679/oj/eng)
- [EU AI Act (2024/1689)](https://eur-lex.europa.eu/eli/reg/2024/1689/oj/eng)
- [Digital Omnibus on AI (2026/1744)](https://eur-lex.europa.eu/eli/reg/2026/1744/oj)
- [project-license](../../github/references/project-license/GUIDE.md)
- [code-review](code-review/GUIDE.md)
- [full-review](../../full-review/SKILL.md#proof-ladder)
