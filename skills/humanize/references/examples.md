---
name: examples
description: "Imitate prompt-leak replacements, visual channel primitives, and channel example packs (chat, email, PRs, docs)."
---

# Golden Examples & Channel Primitives

Use alongside [humanize](../SKILL.md), [write](../../write/SKILL.md), and `fmind-review-human`.

Imitate principles and rhythm rather than rigid templates, skipping sections that do not serve the reader.

Presentation grammar for Sheets and Slides lives in [write/sheets](../../write/references/sheets.md) and [write/slides](../../write/references/slides.md).

## Reader lenses

Pick framing, concept depth, and layout for the active reader instead of applying one fixed structure everywhere.

| Reader                    | First question                         | Highlight first                                            |
| :------------------------ | :------------------------------------- | :--------------------------------------------------------- |
| Teammate or peer engineer | Takeaway and what do you need from me? | Verdict first, practical impact, concrete ask, trace link  |
| Colleague, PM, or Ops     | What changes and why?                  | Plain mental model, 2 to 3 crisp points, practical ask     |
| Busy leader               | Take-home, impact, ask?                | Recommendation, 1 to 3 figures vs baseline, risk, timing   |
| Security lead             | Data movement and controls?            | Data location, access model, fallback and audit controls   |
| Finance or buyer          | Total cost and commitment?             | Annual range, savings vs baseline, lock-in and upkeep      |
| Tech lead (opt-in depth)  | Reliability and Day-2 ops?             | Plain flow plus bottom technical table, rollback, ops load |
| Public reader (OSS, blog) | Why care and can I verify it?          | Concrete takeaway, real example or link, zero hype/leaks   |

## Out-of-place and prompt-leak examples (all surfaces)

Treat private instructions, revision requests (`make it less verbose`, `shorter`, `for execs`), audience briefs, scope constraints, research logs, and drafting chats as silent steering.

| Out-of-place draft                                                              | Better replacement                                                                         | Why                                                      |
| :------------------------------------------------------------------------------ | :----------------------------------------------------------------------------------------- | :------------------------------------------------------- |
| `I checked 4 files, ran git blame, and grepped logs...`                         | `The timeout comes from the 10s retry cap (in thread).`                                    | Share the takeaway, not your trail                       |
| `## Concise overview (trimmed)` / `Less verbose plan`                           | `## Migration plan`                                                                        | Never echo revision prompts in titles or copy            |
| `This document is for...` / `Executive-friendly brief`                          | State the topic and decision ask directly                                                  | Never echo private audience prompts                      |
| `We intentionally omit...` / `As we discussed`                                  | State scope neutrally and report cuts in chat only                                         | Avoid discussion and editing leakage                     |
| `## System layout (Mermaid)`                                                    | `## System layout`                                                                         | Focus on design, not tool                                |
| `## Maturity (honest snapshot)`                                                 | `## Project maturity`                                                                      | Meta-commentary feels fake                               |
| `A calm embedded database`                                                      | `An embedded graph database`                                                               | Style words hurt copy                                    |
| `CVE-2021-44228 lets JNDI...`                                                   | `Flaw (Log4Shell) risks 3 apps`                                                            | Impact + human name first                                |
| `Enable WIF and OIDC with RBAC on the KMS ring.`                                | `Use keyless workload identity (OIDC) so apps reach encryption keys without static keys.`  | Explain acronyms and concepts on first mention           |
| ``Cut `p50` `140ms`, `p95` `290ms`, `CPU` `18%`, `RAM` `412MB` on `eu-west1`.`` | `Search speed tripled (140 ms vs 420 ms) while cutting monthly cost by 70%.`               | Select 1 to 2 baseline metrics and drop backticks        |
| `Saves ~6 hours/week per engineer and cuts risk by 40%.`                        | `Removes manual handoffs. Baseline team effort: [TARGET] ([audit](https://example.test)).` | Never invent unprovable metrics, cite or mark `[TARGET]` |
| Red HTML banner + `How it works`                                                | Plain opener + linked source (or tech table on dev briefs)                                 | Banners look like AI slop                                |
| Mixed `P0` and `Planned` pills in one column                                    | Separate columns or `Decision gate (P0)`                                                   | Max 1 pill per cell, tables only                         |

### Before and after (jargon and backtick cleanup)

Before:

> At 09:12 UTC `checkout-api` returned `502` in `eu-west1` (`pg_pool_max=20`, `read_replica_enabled=false`, `p95=4.2s`, `err_rate=1.8%`).
>
> Scaled instances `2`->`6`, set `pg_pool_max=60`, enabled replica at 09:27 UTC. 15 min impact.

After:

> **European checkout errors are resolved after a 15-minute disruption.**
>
> Under 2% of European checkouts failed between 09:12 and 09:27 UTC after the database connection pool filled up. We tripled pool capacity and enabled a read replica ahead of tonight's peak ([incident timeline](https://example.test/docs/checkout-incident)).
>
> | Area    | Previous limit | Current setup       | Follow-up     |
> | :------ | :------------- | :------------------ | :------------ |
> | DB pool | Saturated (20) | **60 active slots** | Alert at 75%  |
> | Reads   | Single primary | **Replica enabled** | Load test Fri |

## Channel primitives

Apply `~/.agents/DESIGN.md` semantic color tokens (unless client branding applies) instead of ad-hoc palettes or unstyled text walls. Dimensions and API mechanics live in each linked guide.

| Channel                   | Guide                                                                                   | Budget and primitives                                                         | Avoid                                           |
| :------------------------ | :-------------------------------------------------------------------------------------- | :---------------------------------------------------------------------------- | :---------------------------------------------- |
| **Chat**                  | [gws/chat](../../gws/references/chat.md)                                                | ~50-80w: prose, or opener + **bold** bullets + links + ask                    | Emoji, walls, raw HTML, wide tables             |
| **Gmail HTML**            | [write/mail](../../write/references/mail.md)                                            | ~120-160w (~100w replies): `<p>`, **bold**, _italics_, 1-2 color leads, links | Fake banners, headings, Q&A, rainbows           |
| **Google Docs (`.gdoc`)** | [write/doc](../../write/references/doc.md)                                              | 1-2p (~120-250w summary): summary card, color pills, links, tables, PNGs      | Tiny cards, KPI strips, middots                 |
| **Google Docs (`.md`)**   | [write/doc](../../write/references/doc.md#native-markdown-md-dialect)                   | Headings, **bold**/color accents, internal/external links, tech table, PNGs   | Raw HTML, `<details>`, emoji, prose backticks   |
| **GitHub PRs & Docs**     | [github](../../github/SKILL.md), [docs/repository](../../docs/references/repository.md) | `- [x]` checks, Quickstart, human links, showcase diagram                     | Forced README tables, `Nit:`, emoji             |
| **Zensical**              | [docs/site](../../docs/references/site.md)                                              | 4-space admonitions, tabs, highlights, Mermaid, SVG/Typst PNGs                | GitHub `[!IMPORTANT]` alerts, walls             |
| **Slides**                | [write/slides](../../write/references/slides.md)                                        | ~35-75w live (~50-95w async): title + lead, `DRAFT` pill, cards, source       | Pill kickers, variant footers, middots, walls   |
| **Sheets**                | [write/sheets](../../write/references/sheets.md)                                        | 1-page `Overview` (KPIs, 1-2 tables, 1 chart), single-hue scale, `Sources`    | Inline sparklines, ISO headers, dup source cols |

## Channel examples (chat, email, PRs, docs)

Lead with the takeaway, challenge humbly, link by human name, and skip emojis, em dashes, middots, praise openers, and chronological logs.

### 1. Chat message & pushback (plus thread reply)

Structured update (opener, 2 to 3 bold bullets, ask, thread detail):

> Hi Claire, our EU search test passed and we're ready for a 3-day parallel run next week.
>
> - **Speed:** 3x faster
> - **Cost:** €1,800 down to €520/month
> - **Compliance:** all contracts stay in Europe
>
> Does Monday work? Full numbers in the thread.

Humble pushback (~50 words, shared framing, zero low-level flags in main post):

> Hi Alex, let's not expose the internal agent database over direct HTTP.
>
> - **Why:** any compromised agent turn can dump or tamper with the full database.
> - **Safer option:** keep it host-side behind a read-only CLI (no network surface or daemon).
>
> Does that fit your caller needs? Trade-offs are in the thread.

### 2. Email (EN alert & FR client follow-up)

Executive alert (color only first 2 topic leads in HTML, no bottom tech table):

> **Subject:** Approval needed: tonight 20:00 CET patch window
>
> Hi Alice and Marc,
>
> A publicized flaw ([Log4Shell](https://nvd.nist.gov/vuln/detail/cve-2021-44228)) affects three systems. **No signs of breach**, and edge rules have blocked attacks since 10:15 CET.
>
> **Customer impact:** None. Edge WAF is live and 72-hour logs are clean.
>
> **Decision by 18:00 CET:** Approve a **15-minute patch window at 20:00 CET** (staging passed, 5-min rollback).
>
> **Next update:** 21:00 CET. Best, Alex

Customer follow-up FR (`vous`, neutral warmth, concrete nouns):

<!-- typos:off -->

> **Objet :** Suivi facture INV-0042 (8 400 € HT)
>
> Bonjour Claire,
>
> Merci pour nos échanges lors de la revue IA du mois dernier. Notre facture de solde (INV-0042) reste en attente de validation.
>
> **Statut :** le solde de **8 400 € HT** (**10 080 € TTC**) est échu depuis 14 jours.
>
> **Action attendue d'ici jeudi :** pouvez-vous déclencher le virement ou confirmer la date prévue ?
>
> Dites-moi si votre comptabilité a besoin du PDF. Bien cordialement, Alex

<!-- typos:on -->

### 3. GitHub PRs & review comments

Ask concrete questions instead of lecturing or `"Nit:"` tags:

> Clean scope on the export route. Two questions:
>
> - **Tenant check (blocking):** in [export handler](https://example.test/docs/export-route#L42), what stops calling another workspace ID? Could we wire the workspace member guard with a 403 test?
> - **Factory layer (optional):** do we have a second format queued soon? If not, start with one CSV helper and add an abstraction later?

PR description: lead with 1-sentence `## Summary`, checked `## Verification` bullets (live-verified only), and a bottom `## Technical details` table.

### 4. Executive briefs, ADRs & READMEs

- **Executive brief opening**: Lead with title, 1-line lead, titled **Executive summary** card (2 plain paragraphs, human name before IDs), business impact first, and unfamiliar concepts before mechanics.
- **Executive brief closing**: Close with one **Main risk and safeguard** callout, an optional bottom **Technical details** table, and **Sources** (`* Title: link` bullets, including external references even when internal data is synthetic).
- **ADR**: Follow [adr-rfc](../../docs/references/adr-rfc.md), opening with 2 plain paragraphs above a 2 to 3 option table highlighting `(Recommended)`, and cutting boilerplate sections that do not serve the reader.
- **README**: Follow [repository](../../docs/references/repository.md#readme-standard), naming the concrete problem and observable outcomes in plain sentences without forced **Technical details** tables.

### 5. Channel anti-patterns

| Reject                                   | Use instead                                                     | Why                                 |
| :--------------------------------------- | :-------------------------------------------------------------- | :---------------------------------- |
| Flattery opener (`Great PR!...`)         | Factual anchor (`Clean scope on...`)                            | No hollow praise                    |
| `Nit:` or prescriptive directives        | Question + `(optional)` / `(non-blocking)`                      | Challenges without lecturing        |
| Unlabeled gray opener box                | Titled **Executive summary** or **Summary**                     | Reader knows its role fast          |
| Pipe-separated link strip (`A \| B`)     | **Sources** (`* Title: link` bullets)                           | Easy to scan and click              |
| Uncited claims, standards, or benchmarks | Inline human link, footnote, or **Sources** entry per key claim | One-click verification builds trust |
| Forced template sections across channels | Match opening and sections to reader flow and medium            | Templates break story and add noise |
| Dense 2-column `<= 9pt` prose cards      | Single-column bullets or a clean table                          | Tiny columns feel hostile           |
| `<hr>` table on a 3-fact reminder        | Inline bold facts                                               | Matches visual weight to ask        |
