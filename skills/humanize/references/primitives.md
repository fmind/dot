# Visual Primitives and Rewrites

Pick only primitives supported by the target renderer, using `~/.agents/DESIGN.md` colors unless customer branding applies. Never paste raw HTML into Chat, GitHub alerts into Zensical, or fake banners into Gmail.

## Before and After

For investigation-to-takeaway rewrites in team Chat, see [collaboration](examples/collaboration.md#4-investigation-takeaway-and-peer-trade-off-ask).

### Incident Jargon to Plain Update

Before (jargon and backtick wall):

> At 09:12 UTC `checkout-api` returned `502` for `eu-west1` (`pg_pool_max=20`, `read_replica_enabled=false`). Scaled instances `2`->`6`, set `pg_pool_max=60`, enabled replica at 09:27 UTC. 15 min impact (`~1.8%` failed checkouts).

After (plain English on top, compact technical table below):

> **European checkout errors are resolved after a 15-minute disruption.**
>
> Under 2% of European checkouts failed between 09:12 and 09:27 UTC. We tripled database connection capacity and enabled a read replica ahead of tonight's peak.
>
> | Area                 | Previous limit      | Current setup       | Follow-up            |
> | :------------------- | :------------------ | :------------------ | :------------------- |
> | Database connections | Saturated at 20     | **60 active slots** | Alert at 75% load    |
> | Read traffic         | Single primary node | **Replica enabled** | Run load test Friday |

## Channel Primitives

Use semantic color tokens from `~/.agents/DESIGN.md` (canvas, panel, foreground, muted, primary, selection, and soft semantic tints) instead of ad-hoc palettes. Leave layout dimensions and API mechanics to each linked guide.

| Channel                   | Guide                                                                                                      | Target prose budget & supported primitives                                                                  | Avoid                                                              |
| :------------------------ | :--------------------------------------------------------------------------------------------------------- | :---------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------- |
| **Chat**                  | [gws/chat](../../gws/references/chat.md)                                                                   | `~50` to `80`w: short plain prose, or 1-line opener + 2 to 3 bold bullets + ask; thread for detail          | Any emoji, prose walls, raw HTML, oversized tables                 |
| **Gmail HTML**            | [write/mail](../../write/references/mail/GUIDE.md)                                                         | `~120` to `160`w (`~100`w replies): clean `<p>`, 1 to 2 accented leads, linked refs (tech table on dev/ops) | Fake HTML banners, doc headings, Q&A, exec tech tables, rainbows   |
| **Google Docs (`.gdoc`)** | [write/doc](../../write/references/doc/GUIDE.md)                                                           | `1` to `2`p brief (`~120` to `250`w summary + sections): titled summary card, `DRAFT` badge, tables, PNGs   | Cramped tiny cards, KPI tile strips, middot bars                   |
| **Google Docs (`.md`)**   | [dialect](../../write/references/doc/references/dialect.md)                                                | Clear headings, short paragraphs, bullets, bottom tech table, cleanly sized PNGs                            | Raw HTML, `<details>`, emojis, prose backticks                     |
| **GitHub PRs & Docs**     | [github](../../github/SKILL.md), [docs/repository](../../docs/references/repository/GUIDE.md)              | Native `- [x]` checklists, concrete Quickstart, clickable human links + short snippets, showcase diagram    | Forced README tables, `Nit:`, uncompared benchmarks, emojis        |
| **Zensical**              | [docs/site](../../docs/references/site/GUIDE.md)                                                           | 4-space admonitions, tabs, clean Typst PNGs (add `pymdownx.mark` if using `==mark==`)                       | GitHub `[!IMPORTANT]` alerts, dense walls                          |
| **Jira / Confluence**     | [cloud-ops/acli](../../cloud-ops/references/acli.md)                                                       | Native ADF panels, clean lists, compact tables, expand macros                                               | Raw Markdown syntax, emoji clutter                                 |
| **Slides**                | [typst-deck](../../write/references/typst-deck/GUIDE.md), [slides](../../write/references/slides/GUIDE.md) | `~35` to `75`w live (`~50` to `95`w async): title + lead, `DRAFT` pill, cards/tables, source above footer   | Pill kickers, variant footers, heavy borders, middots, prose walls |
| **Sheets**                | [write/sheets](../../write/references/sheets/GUIDE.md)                                                     | 1-page `Overview` (KPI summary, 1 to 2 tables, 1 chart), single-hue scales, currency symbols, `Sources` tab | Cramped inline sparklines, ISO-code headers, repeated source cols  |
