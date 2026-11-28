# Message, Email, Status, and PR Examples

Calibrated targets: 1 to 2 sentence paragraphs, warm human voice, zero em dashes, zero emojis (even in team Chat), zero middot strips, and zero prose backticks.

## 1. Chat Message (plus thread reply)

English (1-line opener, 2 to 3 crisp bold-led bullets, 1-line ask, details in thread):

> Hi Claire, our EU search test passed and we are ready for a 3-day parallel run next week.
>
> - **Speed:** 3x faster than current search
> - **Cost:** drops from €1,800 to €520/month
> - **Compliance:** all contracts stay in Europe
>
> Does Monday work? Full numbers in the thread.

Thread: `10k-query replay: 140 ms median (was 420 ms), ~2 h/mo upkeep, instant fallback.` [Search test](https://fmind.dev/docs/search-test)

French (`tu`, short, structured, 2 crisp bold-led bullets, zero emojis, details in thread):

<!-- typos:off -->

> Hello Thomas, heads-up rapide : je décale la revue sécurité de l'API paiements à demain 16 h.
>
> - **Point bloquant :** contrôle d'accès incomplet sur les webhooks, je valide le correctif avant de signer.
> - **Garde-fou :** la route reste coupée hors staging, zéro exposition en prod.
>
> C'est toujours bon de ton côté pour jeudi ? Infos techniques en thread.

Fil : `Signature vérifiée, mais ID client non recoupé avec le token. Repro ok en staging, patch ~20 lignes.` [Revue](https://fmind.dev/docs/revue-paiements)

<!-- typos:on -->

## 2. Email (EN and FR, and executive alert)

Executive alert (context + human name, 1 to 2 colored leads, zero mechanics, bottom `<hr>` table):

> **Subject:** Approval needed: tonight 20:00 CET patch window
>
> Hi Alice and Marc,
>
> A publicized flaw (Log4Shell) puts three systems (portal, billing, gateway) at risk. **We see no signs of breach**, and edge rules have blocked attacks since 10:15 CET.
>
> **Customer impact today:** None. Edge WAF is live; 72-hour logs are clean.
>
> **Decision needed by 18:00 CET:** Approve a **15-minute window tonight at 20:00 CET** for the permanent patch (staging passed, 5-minute rollback).
>
> **Next update:** Confirmation at 21:00 CET.
>
> ---
>
> | Technical details | Status                                                                      |
> | :---------------- | :-------------------------------------------------------------------------- |
> | **Advisory**      | [CVE-2021-44228](https://nvd.nist.gov/vuln/detail/CVE-2021-44228) (CVSS 10) |
> | **Scope**         | customer-portal, billing-api, partner-gateway (Log4j 2.14.1)                |
> | **Fix**           | Edge WAF live; upgrade to Log4j 2.17.1 at 20:00 CET                         |
>
> Best, Médéric

Customer follow-up EN (warm opener, colored leads, separate offer, no `<hr>` table):

> **Subject:** Pending final invoice INV-2026-042 (€8,400)
>
> Hi Claire, thanks again for last month's AI review. Invoice INV-2026-042 is still open, and I wanted to check in case it stalled.
>
> **Payment status:** **€8,400** was due Nov 14 (14 days past due).
>
> **Action needed by Dec 4:** Please settle the invoice or share the transfer date.
>
> Let me know if finance needs the PDF resent. Best, Médéric

Customer follow-up FR (`vous`, polite neutral warmth, concrete subjects, colored leads, no table):

<!-- typos:off -->

> **Objet :** Suivi facture de solde FAC-2026-042 (8 400 € HT)
>
> Bonjour Claire,
>
> Merci encore pour nos échanges lors de la revue d'architecture IA le mois dernier. Je vois que notre facture de solde (FAC-2026-042) reste en attente, et je souhaitais m'assurer qu'elle n'est pas bloquée en validation.
>
> **Statut du règlement :** le solde de **8 400 € HT** (**10 080 € TTC**) est arrivé à échéance le 14 novembre 2026 (14 jours de retard).
>
> **Action attendue d'ici le 4 décembre :** pourriez-vous déclencher le virement ou m'indiquer la date de règlement prévue ?
>
> Dites-moi si votre comptabilité a besoin du PDF à nouveau ou d'une mise à jour du bon de commande.
>
> Bien cordialement, Médéric

<!-- typos:on -->

## 3. Status Update

> **European search: on track for Friday switchover.**
>
> - Shadow replay hit 140 ms median (was 420 ms), zero regressions.
> - Backups and fallback alerts are live in staging.
>
> **Next step:** Marc to confirm Friday 14:00 CET cutover by Thursday noon.

## 4. Pull Request (summary, checklist, and bottom table)

> ## Summary
>
> Wires up European search in Belgium for next week's 3-day shadow test with zero user impact.
>
> ## Verification
>
> - [x] 10k staging queries: 140 ms median (was 420 ms), zero errors.
> - [x] Timeout fallback, unit, and lint checks pass.
>
> ## Technical details
>
> | Area    | Change                                            |
> | :------ | :------------------------------------------------ |
> | Service | Qdrant adapter in search-gateway (`europe-west1`) |

## 5. Message Anti-Patterns

<!-- typos:off -->

| Reject                                      | Use instead                                                | Why                       |
| :------------------------------------------ | :--------------------------------------------------------- | :------------------------ |
| Cold opener (`Approval needed:`)            | Context opener + colored ask                               | Abrupt asks feel harsh    |
| `J'ai beaucoup apprécié...` / `Bien à vous` | `Merci encore pour nos échanges...` / `Bien cordialement,` | Fake emotion rings hollow |
| `Elle s'élève à 8 400 €`                    | Name subject (`le solde`, `la facture`)                    | Direct nouns scan faster  |
| `pour faciliter son suivi comptable`        | `m'assurer qu'elle n'est pas bloquée`                      | Avoids over-involvement   |
| Flat Chat prose or any emoji                | Opener + 2 bold bullets, zero emojis                       | Scannable and human       |
| `<hr>` table on 3-fact reminder             | Inline bold facts                                          | Matches weight to ask     |

<!-- typos:on -->
