# Visual Primitives

Actively apply renderer-supported **bold**, _italics_, semantic colors (`~/.agents/DESIGN.md`, unless client branding applies), links, callouts, tables, and diagrams.

Use them to help readers scan effortlessly without visual clutter. See [channels](examples/channels.md) for concrete voice examples.

## Channel primitives

Apply `~/.agents/DESIGN.md` semantic color tokens instead of ad-hoc palettes or unstyled text walls. Dimensions and API mechanics live in each linked guide.

| Channel                   | Guide                                                                                         | Budget and primitives                                                         | Avoid                                           |
| :------------------------ | :-------------------------------------------------------------------------------------------- | :---------------------------------------------------------------------------- | :---------------------------------------------- |
| **Chat**                  | [gws/chat](../../gws/references/chat.md)                                                      | ~50-80w: prose, or opener + **bold** bullets + links + ask                    | Emoji, walls, raw HTML, wide tables             |
| **Gmail HTML**            | [write/mail](../../write/references/mail.md)                                                  | ~120-160w (~100w replies): `<p>`, **bold**, _italics_, 1-2 color leads, links | Fake banners, headings, Q&A, rainbows           |
| **Google Docs (`.gdoc`)** | [write/doc](../../write/references/doc/GUIDE.md)                                              | 1-2p (~120-250w summary): summary card, color pills, links, tables, PNGs      | Tiny cards, KPI strips, middots                 |
| **Google Docs (`.md`)**   | [write/doc](../../write/references/doc/GUIDE.md#native-markdown-md-dialect)                   | Headings, **bold**/color accents, internal/external links, tech table, PNGs   | Raw HTML, `<details>`, emoji, prose backticks   |
| **GitHub PRs & Docs**     | [github](../../github/SKILL.md), [docs/repository](../../docs/references/repository/GUIDE.md) | `- [x]` checks, Quickstart, human links, showcase diagram                     | Forced README tables, `Nit:`, emoji             |
| **Zensical**              | [docs/site](../../docs/references/site.md)                                                    | 4-space admonitions, tabs, highlights, Mermaid, SVG/Typst PNGs                | GitHub `[!IMPORTANT]` alerts, walls             |
| **Slides**                | [write/slides](../../write/references/slides.md)                                              | ~35-75w live (~50-95w async): title + lead, `DRAFT` pill, cards, source       | Pill kickers, variant footers, middots, walls   |
| **Sheets**                | [write/sheets](../../write/references/sheets.md)                                              | 1-page `Overview` (KPIs, 1-2 tables, 1 chart), single-hue scale, `Sources`    | Inline sparklines, ISO headers, dup source cols |
