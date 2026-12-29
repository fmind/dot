---
name: analytics-gsc
description: "Query GA4 and Search Console via MCP, APIs, BigQuery exports, GTM, and Consent Mode v2."
---

# Google Analytics 4 & Search Console

Measure site acquisition, conversions, and organic search performance using official read-only MCP access, bounded API calls, and unsampled **BigQuery** exports.

## Google Analytics 4 (GA4)

- Distinguish the **Data API** (reports, funnels, realtime) from the **Admin API** (properties, conversions, data streams).
- Pass the numeric **Property ID** to APIs and MCP tools, never the `G-...` **Measurement ID** used in frontend tags.
- Register `googleanalytics/google-analytics-mcp` project-scoped per [mcp-setup](../../agent-harnesses/references/mcp-setup.md) in read-only mode (add `--allow-write` only when approved).
- Use isolated ADC holding `analytics.readonly` outside `~/.config/gcloud` (never hardcode `GOOGLE_APPLICATION_CREDENTIALS`).
- Filter internal developer traffic and known bots before interpreting conversion rates or bounce metrics.

```json
{
  "mcpServers": {
    "google-analytics": {
      "command": "uvx",
      "args": ["--from", "analytics-mcp==<version>", "analytics-mcp"]
    }
  }
}
```

## Google Search Console (GSC)

- Google publishes no official first-party **GSC** MCP server, so prefer the **Search Console API** or **Bulk Data Export** to **BigQuery** over unvetted third-party MCP wrappers.
- Track clicks, impressions, CTR, average position, sitemaps, and URL inspection status alongside technical SEO and **Core Web Vitals** per [web-frontend](../../web-frontend/SKILL.md).
- Compare identical date windows and brand versus non-brand queries before drawing SEO conclusions.

## BigQuery Raw Exports (Preferred Source of Truth)

- Enable daily **GA4** and **Search Console** exports into **BigQuery** (regional EU dataset for GDPR clients) to avoid UI sampling and thresholding.
- Always dry-run first, prune date partitions (`_TABLE_SUFFIX` or `data_date`), and cap `--maximum_bytes_billed` per [bigquery](../../gcloud/references/bigquery.md).
- Expose curated SQL views for **Looker Studio** instead of hard-coding dashboard logic inside the UI.

```sql
-- GA4 daily event counts (dry-run first, prune _TABLE_SUFFIX):
SELECT event_name, COUNT(*) AS events
FROM `<project>.analytics_<property_id>.events_*`
WHERE _TABLE_SUFFIX BETWEEN @start_date AND @end_date
GROUP BY 1 ORDER BY events DESC LIMIT 25
```

```sql
-- Search Console top non-brand queries (dry-run first, prune data_date):
SELECT query, SUM(clicks) AS clicks, SUM(impressions) AS impressions,
  SAFE_DIVIDE(SUM(clicks), SUM(impressions)) AS ctr
FROM `<project>.searchconsole.searchdata_site_impression`
WHERE data_date >= @since
  AND is_anonymized_query = FALSE
  AND NOT REGEXP_CONTAINS(LOWER(query), @brand_pattern)
GROUP BY 1 ORDER BY clicks DESC LIMIT 25
```

## Tag Manager & Consent Mode v2 (EU / CNIL)

- Skip **GTM** on simple static sites. Deploy **Server-Side GTM** on **Cloud Run** (digest-pinned behind a **Load Balancer** and **Cloud Armor**) only when first-party scrubbing justifies it.
- Initialize default consent as `denied` before loading any Google tag, using **Basic** mode for strict zero-ping compliance or **Advanced** mode only after legal review.
- Strip PII from URLs, page titles, `utm_*`, and dataLayer events, enforce nonce **CSP** per [floors](../../web-frontend/references/floors.md), and require approval before publishing **GTM** containers.

```html
<script>
  window.dataLayer = window.dataLayer || [];
  function gtag() { dataLayer.push(arguments); }
  gtag("consent", "default", {
    ad_storage: "denied",
    analytics_storage: "denied",
    ad_user_data: "denied",
    ad_personalization: "denied",
  });
</script>
```

## Gotchas

- **Keep client exports out of Git**: Store CSV, JSON, and report snapshots in approved customer workspaces or scratch paths outside public repositories.
- **No silent double-firing**: Confirm **GA4** page views are not emitted both by hardcoded `gtag.js` and by **GTM**.
- **Account for export lag**: **GA4** daily tables and **Search Console** bulk exports lag by 1 to 2 days, so exclude incomplete trailing days from trends.
- **Honor GDPR deletion requests**: Confirm retention windows and consent signals before building user-level joins in **BigQuery**.

## Documentation

- [google-analytics-mcp](https://github.com/googleanalytics/google-analytics-mcp)
- [Google Analytics Data API](https://developers.google.com/analytics/devguides/reporting/data/v1)
- [Google Search Console API](https://developers.google.com/webmaster-tools)
- [bigquery](../../gcloud/references/bigquery.md)
