---
name: ai-seo
description: "Audit and improve AI search visibility (GEO/AEO), crawler access, extractable answer blocks, and fact consistency."
---

# AI Search Optimization (GEO & AEO)

Improve how public docs, articles, and landing pages are crawled, extracted, and cited by AI search engines (Google AI Overviews, ChatGPT, Perplexity, Claude) without hype or fabricated proof.

Keep public copy aligned with [humanize](../../humanize/SKILL.md) and the landing-page firewall in [ui-design](../../web-frontend/references/ui-design.md).

## 1. Audit crawler access & `robots.txt`

- **Separate crawler roles**: Treat search discovery (`Googlebot`, `Bingbot`, `OAI-SearchBot`, `PerplexityBot`, `Claude-SearchBot`), user-triggered retrieval (`ChatGPT-User`, `Claude-User`, `Perplexity-User`), and model training (`GPTBot`, `ClaudeBot`, `Google-Extended`) independently rather than blocking all bots together.
- **Default wildcard allow**: Prefer `User-agent: *` allow with named groups only for deliberate training opt-outs, since named groups override `*` for that bot and allowlists silently drop newer search crawlers.
- **Check HTTP and WAF behavior**: Probe `robots.txt` and priority URLs with `xh` ([http-probing](../../engineering/references/http-probing.md)), verifying RFC 9309 status handling (`4xx` allows all, `5xx` disallows all) and checking CDN/WAF bot rules separately since bot-verified CDNs treat non-official probe IPs differently. Treat blocks as findings, never bypass them.

## 2. Improve extractability & fact consistency

- **Self-contained answer blocks**: Lead priority pages with a crisp definition and standalone claims that remain accurate when extracted without surrounding paragraphs.
- **Comparison and proof craft**: Use tight comparison tables for `X vs Y` queries, cite primary sources for every metric, and display clear author attribution and update dates.
- **Single source of truth**: Keep pricing, limits, features, and dates identical across landing pages, docs, and structured data (JSON-LD matching visible text, checking Google's currently supported rich-result types instead of retired FAQ/HowTo schemas).

## 3. Measure decision prompts & fix gaps

- **Track high-intent prompts**: Monitor a focused list of revenue- or decision-relevant prompts (category discovery, comparisons, integrations, pricing) instead of vanity glossary definitions, running each multiple times to separate volatility from real shifts.
- **Fix root causes first**: When an assistant states an outdated or vague fact, make the canonical source page state it plainly before tuning anything else. When competitors win citations, compare extractability, freshness, and third-party corroboration.
- **Pair with GSC and GA4**: Correlate AI visibility changes with Search Console branded queries and GA4 delayed visits rather than relying on direct AI referrer counts alone.

Method ideas adapted from [coreyhaines31/marketingskills](https://github.com/coreyhaines31/marketingskills) (MIT), no text copied.
