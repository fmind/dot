---
name: analytics-gsc
description: "Query Google Analytics 4 and Search Console via official MCP, APIs, and BigQuery raw exports."
---

# Google Analytics 4 & Search Console

Measure site acquisition, conversions, and organic search performance using official read-only MCP access, bounded API calls, and unsampled **BigQuery** exports.

## Google Analytics 4 (GA4)

- Distinguish the **Data API** (reports, funnels, realtime) from the **Admin API** (properties, conversions, data streams).
- Pass the numeric **Property ID** to APIs and MCP tools, never the `G-...` **Measurement ID** used in frontend tags.
- Register the official `googleanalytics/google-analytics-mcp` server only in `.agents/mcp_config.json` per [mcp-setup](../../agent-harnesses/references/mcp-setup.md), using ADC and read-only default mode (add `--allow-write` only when explicitly approved).
- Filter internal developer traffic and known bots before interpreting conversion rates or bounce metrics.

```json
{
  "mcpServers": {
    "google-analytics": {
      "command": "uvx",
      "args": ["--from", "analytics-mcp==<version>", "analytics-mcp"],
      "env": {
        "GOOGLE_APPLICATION_CREDENTIALS": "<path-to-adc-or-use-adc>"
      }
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
WHERE data_date >= @since AND is_anonymized_query = FALSE
GROUP BY 1 ORDER BY clicks DESC LIMIT 25
```

## Gotchas

- **Keep client exports out of Git**: Store CSV, JSON, and report snapshots in approved customer workspaces or scratch paths outside public repositories.
- **Account for export lag**: **GA4** daily tables and **Search Console** bulk exports lag by 1 to 2 days, so exclude incomplete trailing days from trends.
- **Honor GDPR deletion requests**: Confirm retention windows and consent signals before building user-level joins in **BigQuery**.

## Documentation

- [google-analytics-mcp](https://github.com/googleanalytics/google-analytics-mcp)
- [Google Analytics Data API](https://developers.google.com/analytics/devguides/reporting/data/v1)
- [Google Search Console API](https://developers.google.com/webmaster-tools)
- [bigquery](../../gcloud/references/bigquery.md)
