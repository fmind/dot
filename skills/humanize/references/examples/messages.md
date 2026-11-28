# Message, Email, Status, and PR Examples

Calibrated targets for everyday colleague, customer, and executive messages: short 1 to 2 sentence paragraphs, warm human voice, zero em dashes, zero middot strips, zero prose backticks, and zero emojis on emails or PRs (light emojis in casual teammate Chat only when matching the thread).

## 1. Chat Message (plus thread reply)

> Hi Claire, our European search test passed and we are ready for a 3-day parallel run next week.
>
> - **Speed:** 3x faster than current search
> - **Cost:** drops from €1,800 to €520/month
> - **Compliance:** all contracts stay inside Europe
>
> Does Monday work? Full numbers and links are in the thread.

Thread reply:

> 10k-query replay: 140 ms median (was 420 ms), ~2 h/month upkeep, instant fallback. Full note: [Search test](https://fmind.dev/docs/search-test).

## 2. Email (EN and FR, and executive alert)

Executive alert (gentle context + human name, 1 to 2 purposeful colored leads, zero mechanics, bottom `<hr>` table for multi-field technical details):

> **Subject:** Approval needed: tonight 20:00 CET patch window
>
> Hi Alice and Marc,
>
> A publicized flaw (Log4Shell) puts three customer systems (portal, billing, partner gateway) at risk. **We see no signs of breach**, and a temporary shield has blocked attacks since 10:15 CET.
>
> **Customer impact today:** None. Edge firewall rules are live; 72-hour logs are clean.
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

Customer follow-up (warm opener, amber `#934900` + blue `#174EA6` leads, separate helper line, **skip** `<hr>` table when 3 inline facts suffice):

> **Subject:** Pending final invoice INV-2026-042 (€8,400)
>
> Hi Claire,
>
> Thank you again for collaborating on last month's AI architecture review. Our final invoice (INV-2026-042) is still open, and I wanted to check in case it stalled in processing.
>
> **Payment status:** The final balance of **€8,400** was due on Nov 14 (14 days past due).
>
> **Action needed by Dec 4:** Please settle the invoice or share the scheduled transfer date.
>
> Let me know if your finance team needs the PDF resent or an updated PO reference.
>
> Best, Médéric

French (`vous`, space before `?` and `:`):

<!-- typos:off -->

> **Objet :** Validation du test de recherche en Europe lundi
>
> Bonjour Marc,
>
> Les tests sur 10 000 requêtes sont concluants. Je propose un test lundi en Belgique, avant bascule vendredi 4 décembre :
>
> - **Conformité :** contrats hébergés en Europe.
> - **Gains :** 3x plus rapide et ~15 000 € économisés/an.
> - **Sécurité :** secours immédiat (~2 h/mois de suivi).
>
> Pouvez-vous confirmer d'ici vendredi 17 h ? Bien cordialement, Médéric

<!-- typos:on -->

## 3. Status Update

> **European search: on track for Friday switchover.**
>
> - Shadow replay hit 140 ms median (was 420 ms) with zero regressions.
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
> - [x] Verified timeout fallback; unit and lint checks pass.
>
> ## Technical details
>
> | Area    | Change                                            |
> | :------ | :------------------------------------------------ |
> | Service | Qdrant adapter in search-gateway (`europe-west1`) |

## 5. Message Anti-Patterns

| Reject                                              | Use instead                                                         | Why                          |
| :-------------------------------------------------- | :------------------------------------------------------------------ | :--------------------------- |
| `Approval needed: patch tonight.` (no opener)       | Gentle 2-sentence context opener, then colored **Decision needed:** | Cold abrupt asks feel harsh  |
| `Dear Claire, ... Kind regards,` (stiff AP prose)   | `Hi Claire,` + warm reference to shared work + `Best, Médéric`      | Sounds human, not automated  |
| Red + green + blue + amber leads                    | 1 to 2 purposeful accent colors max                                 | Rainbows add noise           |
| Forced bottom table on a 3-fact reminder            | Inline bold facts; save `<hr>` tables for multi-field details       | Matches visual weight to ask |
| Combining payment ask + resend offer in 1 long line | Short action line, then brief helper paragraph below                | Keeps the ask scannable      |
