# Visual Primitives and Rewrites

Pick only primitives supported by the target renderer, using `~/.agents/DESIGN.md` colors (unless customer branding applies). Never paste raw HTML into Chat, GitHub alerts into Zensical, or fake banners into Gmail.

## Before and After

Before (jargon and backtick wall):

> At 09:12 UTC `checkout-api` returned `502` for `eu-west1` (`pg_pool_max=20`, `read_replica_enabled=false`). Scaled instances `2`->`6`, set `pg_pool_max=60`, enabled replica at 09:27 UTC; 15 min impact (`~1.8%` failed checkouts).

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

Palette defaults (`~/.agents/DESIGN.md`): canvas `#FFFFFF`, panel `#F1F3F4`, ink `#202124`, muted `#595D62`, primary `#174EA6`, selection `#D2E3FC`, success `#0D652D` on `#CEEAD6`, warning `#934900` on `#FEEFC3`, error `#A50E0E` on `#FAD2CF`.

| Channel                   | Guide                                                                                                      | Target & supported primitives                                                                                          | Avoid                                                              |
| :------------------------ | :--------------------------------------------------------------------------------------------------------- | :--------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------- |
| **Chat**                  | [gws/chat](../../gws/references/chat.md)                                                                   | `~50` to `80`w: 1 to 2 sentence opener, 2 to 3 bold-led bullets, 1-line ask; thread reply for details                  | Any emoji, headings, Markdown tables, prose walls                  |
| **Gmail HTML**            | [write/mail](../../write/references/mail/GUIDE.md)                                                         | `~120` to `160`w (`~100`w replies): clean `<p>`, 1 to 2 colored bold leads, selective `<hr>` + bottom tech table       | Fake HTML banners, doc headings, Q&A, rainbows, dashboard tables   |
| **Google Docs (`.gdoc`)** | [write/doc](../../write/references/doc/GUIDE.md)                                                           | `~120` to `250`w brief: top blue band, `DRAFT` pill when drafting, titled 2-para summary box, green row, PNGs          | Cramped `<= 9pt` cards, KPI tile strips, Grid/Flexbox, middot bars |
| **Google Docs (`.md`)**   | [dialect](../../write/references/doc/references/dialect.md)                                                | Clear headings, short paragraphs, bullets, bottom tech table, `<= 440pt` PNGs                                          | Raw HTML, `<details>`, emojis, prose backticks                     |
| **GitHub PRs & Docs**     | [github](../../github/SKILL.md), [docs/repository](../../docs/references/repository/GUIDE.md)              | Native `- [x]` checklists, concrete Quickstart, clickable human links + short snippets, showcase C1/C2 diagram         | Forced README tables, `Nit:`, uncompared benchmarks, emojis        |
| **Zensical**              | [docs/site](../../docs/references/site/GUIDE.md)                                                           | `==mark==`, 4-space admonitions, tabs, clean Typst PNGs                                                                | GitHub `[!IMPORTANT]` alerts, dense walls                          |
| **Jira / Confluence**     | [cloud-ops/acli](../../cloud-ops/references/acli.md)                                                       | Native ADF panels, clean lists, compact tables, expand macros                                                          | Raw Markdown syntax, emoji clutter                                 |
| **Slides**                | [typst-deck](../../write/references/typst-deck/GUIDE.md), [slides](../../write/references/slides/GUIDE.md) | `~35` to `75`w live (`~50` to `95`w async): blue bar, title + lead, `DRAFT` pill, `>= 20pt` cards, source above footer | Pill kickers, variant footers, heavy borders, middots, prose walls |
| **Sheets**                | [write/sheets](../../write/references/sheets/GUIDE.md)                                                     | 1-page `Overview` (3 KPI cards, 1 to 2 tables, 1 chart), single-hue color scales, `$`/`€`, native Table, `Sources` tab | `SPARKLINE`, `USD`/`EUR` headers, untrusted `USER_ENTERED` text    |
