# Visual Primitives and Rewrites

Actively apply renderer-supported **bold**, _italics_, semantic colors (`~/.agents/DESIGN.md`, unless client branding applies), links, callouts, tables, and diagrams.

Use them to help readers scan effortlessly without visual clutter.

## Before and after

For Chat investigation rewrites, see [collaboration](examples/collaboration.md#4-investigation-takeaway-and-peer-trade-off-ask).

### Incident jargon to plain update

Before:

> At 09:12 UTC `checkout-api` returned `502` for `eu-west1` (`pg_pool_max=20`, `read_replica_enabled=false`).
>
> Scaled instances `2`->`6`, set `pg_pool_max=60`, enabled replica at 09:27 UTC. 15 min impact (`~1.8%` failed checkouts).

After:

> **European checkout errors are resolved after a 15-minute disruption.**
>
> Under 2% of European checkouts failed between 09:12 and 09:27 UTC. We tripled DB capacity and enabled a read replica ahead of tonight's peak.
>
> | Area    | Previous limit | Current setup       | Follow-up     |
> | :------ | :------------- | :------------------ | :------------ |
> | DB pool | Saturated (20) | **60 active slots** | Alert at 75%  |
> | Reads   | Single primary | **Replica enabled** | Load test Fri |

## Channel primitives

Apply `~/.agents/DESIGN.md` semantic color tokens instead of ad-hoc palettes or unstyled text walls. Dimensions and API mechanics live in each linked guide.

| Channel                   | Guide                                                                                         | Budget and primitives                                                         | Avoid                                           |
| :------------------------ | :-------------------------------------------------------------------------------------------- | :---------------------------------------------------------------------------- | :---------------------------------------------- |
| **Chat**                  | [gws/chat](../../gws/references/chat.md)                                                      | ~50-80w: prose, or opener + **bold** bullets + links + ask                    | Emoji, walls, raw HTML, wide tables             |
| **Gmail HTML**            | [write/mail](../../write/references/mail.md)                                                  | ~120-160w (~100w replies): `<p>`, **bold**, _italics_, 1-2 color leads, links | Fake banners, headings, Q&A, rainbows           |
| **Google Docs (`.gdoc`)** | [write/doc](../../write/references/doc/GUIDE.md)                                              | 1-2p (~120-250w summary): summary card, color pills, links, tables, PNGs      | Tiny cards, KPI strips, middots                 |
| **Google Docs (`.md`)**   | [write/doc](../../write/references/doc/GUIDE.md#native-markdown-md-dialect)                   | Headings, **bold**/color accents, internal/external links, tech table, PNGs   | Raw HTML, `<details>`, emoji, prose backticks   |
| **GitHub PRs & Docs**     | [github](../../github/SKILL.md), [docs/repository](../../docs/references/repository/GUIDE.md) | `- [x]` checks, Quickstart, human links, showcase diagram                     | Forced README tables, `Nit:`, emoji             |
| **Zensical**              | [docs/site](../../docs/references/site/GUIDE.md)                                              | 4-space admonitions, tabs, Mermaid, SVG/Typst PNGs (`pymdownx.mark`)          | GitHub `[!IMPORTANT]` alerts, walls             |
| **Jira / Confluence**     | [cloud-ops/acli](../../cloud-ops/references/saas-ops.md#atlassian)                            | ADF panels, lists, compact tables, expand macros                              | Raw Markdown, emoji                             |
| **Slides**                | [slides](../../write/references/slides/GUIDE.md)                                              | ~35-75w live (~50-95w async): title + lead, `DRAFT` pill, cards, source       | Pill kickers, variant footers, middots, walls   |
| **Sheets**                | [write/sheets](../../write/references/sheets/GUIDE.md)                                        | 1-page `Overview` (KPIs, 1-2 tables, 1 chart), single-hue scale, `Sources`    | Inline sparklines, ISO headers, dup source cols |
